package logging

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// redactedPassword replaces a masked password.
const redactedPassword = "xxxxx"

// apiKeyPattern matches a provider API key: Anthropic (sk-ant-), OpenRouter
// (sk-or-) and OpenAI (sk-, sk-proj-) keys all start with "sk-". A provider
// error can quote part of one. A key the provider already masked with
// asterisks is too short to match.
var apiKeyPattern = regexp.MustCompile(`(^|[^A-Za-z0-9_-])sk-[A-Za-z0-9_-]{8,}`)

// A query or fragment parameter is secret, and dropped from logged URLs, when
// its name ends in one of secretQuerySuffixes or is one of secretQueryParams.
// Both are compared without regard to case. The suffixes cover names such as
// x-api-key, subscription-key, private_token, client_secret, X-Amz-Signature,
// X-Amz-Credential and sslpassword.
var (
	secretQuerySuffixes = []string{"key", "token", "secret", "signature", "password", "credential"}
	secretQueryParams   = map[string]bool{
		"passwd": true, "pass": true, "auth": true, "authorization": true, "sig": true,
	}
)

var (
	urlPattern = regexp.MustCompile("[a-zA-Z][a-zA-Z0-9+.-]*://[^\\s\"'`<>]+")
	// keywordPasswordPattern matches password=value in a key/value PostgreSQL
	// DSN, with the value bare or single-quoted.
	keywordPasswordPattern = regexp.MustCompile(`(?i)\b((?:ssl)?password)=('(?:[^'\\]|\\.)*'|[^\s'` + "`" + `]+)`)
	// openAuthorityPattern matches a URL with nothing to end its host before the
	// text ends, or before a double quote, escaped or not, that may close a JSON
	// string. The first group runs through "://". The last is what follows the
	// host: an ellipsis, space, and the end or the quote.
	openAuthorityPattern = regexp.MustCompile("([a-zA-Z][a-zA-Z0-9+.-]*://)[^\\s\"'`<>/?#]+?((?:\\.\\.\\.|…)?\\s*(?:$|\\\\*\"))")
	// plainHostPortPattern matches an authority with a colon that is plainly a
	// host: a bracketed IPv6 address, localhost or a dotted name, then a port or
	// nothing, then any punctuation around the URL. The first group is the port.
	plainHostPortPattern = regexp.MustCompile(`^(?:\[[0-9a-fA-F]*:[0-9a-fA-F:.]*(?:%[^\]]*)?\]|localhost|[^:\[\]]*\.[^:\[\]]*)(?::([0-9]*))?[.,;:!)\]}…]*$`)
	// ipAuthorityPattern matches an authority that is an IP address, with a port
	// or without. No user name looks like one.
	ipAuthorityPattern = regexp.MustCompile(`^(?:\[[0-9a-fA-F]*:[0-9a-fA-F:.]*(?:%[^\]]*)?\]|(?:[0-9]{1,3}\.){3}[0-9]{1,3})(?::[0-9]*)?[.,;:!)\]}…]*$`)
	// jsonStringPattern matches a JSON string literal.
	jsonStringPattern = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
)

// RedactURL returns raw, a URL, configured endpoint or DSN, safe to log or to
// put in an error: userinfo is removed, except that a postgres:// or
// postgresql:// URL keeps its user name and has its password masked;
// secret query and fragment parameters are dropped; and a key/value DSN has its
// password masked. A URL that does not parse, or whose userinfo may hold an
// unescaped /, ? or # (see hidesUserinfo), also loses its user name and whole
// query.
func RedactURL(raw string) string {
	if !strings.Contains(raw, "://") {
		if keywordPasswordPattern.MatchString(raw) || strings.ContainsAny(raw, " \t\r\n") || !strings.ContainsAny(raw, "@?#") {
			return keywordPasswordPattern.ReplaceAllString(raw, "${1}="+redactedPassword)
		}
		// An endpoint with its scheme left out.
		return strings.TrimPrefix(RedactURL("http://"+raw), "http://")
	}
	u, err := url.Parse(raw)
	if err != nil || hidesUserinfo(raw) {
		return redactUnparsed(raw)
	}
	changed := false
	if u.User != nil {
		changed = true
		_, hasPassword := u.User.Password()
		switch {
		case (u.Scheme == "postgres" || u.Scheme == "postgresql") && hasPassword:
			u.User = url.UserPassword(u.User.Username(), redactedPassword)
		case u.Scheme == "postgres" || u.Scheme == "postgresql":
		default:
			u.User = nil
		}
	}
	if query, dropped := dropSecretParams(u.RawQuery, "&;", isSecretQueryPair); dropped {
		changed = true
		u.RawQuery = query
	}
	// The fragment is read from raw, because u.EscapedFragment may re-encode it
	// and so move where its pairs begin and end. A ? separates the parameters in
	// a fragment such as "/callback?access_token=...".
	_, rawFragment, _ := strings.Cut(raw, "#")
	fragment, droppedFromFragment := dropSecretParams(rawFragment, "&;?", isSecretFragmentPair)
	if droppedFromFragment {
		changed = true
		u.Fragment, u.RawFragment = "", ""
	}
	if !changed {
		return raw
	}
	if droppedFromFragment && fragment != "" {
		return u.String() + "#" + fragment
	}
	return u.String()
}

// dropSecretParams returns params without the pairs that isSecret matches, and
// reports whether it dropped any. Any byte of separators ends a pair. A secret
// may hold an unescaped ; or ?, so what follows a dropped pair after one of
// those, up to the next name=value pair or &, is dropped with it.
func dropSecretParams(params, separators string, isSecret func(pair string) bool) (string, bool) {
	var kept strings.Builder
	var separator byte // the one before the current pair
	var started, dropped, inSecret, startsQuery bool
	for {
		end := strings.IndexAny(params, separators)
		pair := params
		if end >= 0 {
			pair = params[:end]
		}
		// A dropped pair leaves its ? to the next pair that is kept.
		startsQuery = startsQuery || separator == '?'
		switch {
		case isSecret(pair):
			dropped, inSecret = true, true
		case inSecret && (separator == ';' || separator == '?') && !strings.Contains(pair, "="):
		default:
			if startsQuery {
				separator = '?'
			}
			if separator != 0 && (started || separator == '?') {
				kept.WriteByte(separator)
			}
			kept.WriteString(pair)
			started, inSecret, startsQuery = true, false, false
		}
		if end < 0 {
			return kept.String(), dropped
		}
		separator, params = params[end], params[end+1:]
	}
}

func isSecretQueryPair(pair string) bool {
	name, _, _ := strings.Cut(pair, "=")
	if decoded, err := url.QueryUnescape(name); err == nil {
		name = decoded
	}
	return isSecretQueryParam(name)
}

// isSecretFragmentPair is isSecretQueryPair for a fragment, where a part
// without = is an anchor or a route, not a parameter.
func isSecretFragmentPair(pair string) bool {
	return strings.Contains(pair, "=") && isSecretQueryPair(strings.TrimPrefix(pair, "/"))
}

func isSecretQueryParam(name string) bool {
	name = strings.ToLower(name)
	return secretQueryParams[name] || slices.ContainsFunc(secretQuerySuffixes, func(suffix string) bool {
		return strings.HasSuffix(name, suffix)
	})
}

// hidesUserinfo reports whether an @ after the apparent end of raw's authority
// may be the real end of its userinfo. url.Parse accepts
// "http://user:12/34@host" as host "user", port "12" and path "/34@host". Such
// an @ is read as part of a path or query only when the authority is plainly a
// host (it has a dot, or is localhost) and no colon comes before the @, so no
// password can be there. A valid URL with a port and a later @ is cut too: a
// dotted user name with a password that starts with digits and a /, ? or # has
// the same shape as a host and port.
func hidesUserinfo(raw string) bool {
	_, rest, found := strings.Cut(raw, "://")
	end := strings.IndexAny(rest, "/?#")
	at := strings.LastIndex(rest, "@")
	if !found || end < 0 || at < end {
		return false
	}
	host := rest[:end]
	plainHost := host == "localhost" || strings.Contains(host, ".")
	return !plainHost || strings.Contains(rest[:at], ":")
}

// redactUnparsed cuts raw, a URL that url.Parse rejects or may misread, down to
// its host and path. It drops everything up to the last @, because an unescaped
// password may hold a slash. When a ? or # comes before that @, the password
// cannot be told apart from the query, so only the scheme is kept.
func redactUnparsed(raw string) string {
	scheme, rest, _ := strings.Cut(raw, "://")
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		if strings.ContainsAny(rest[:i], "?#") {
			return scheme + "://" + redactedPassword
		}
		rest = rest[i+1:]
	}
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	return scheme + "://" + rest
}

// RedactURLError returns err with credentials removed when it is a *url.Error,
// the type that net/url and net/http return with the whole URL inside. The
// result is still a *url.Error with the same cause, so errors.Is, errors.As and
// Timeout keep working. Causes that quote the URL are replaced: the reason
// for a URL that held something to remove and either failed to parse or had no
// scheme (it can quote part of the credentials), a cause for a URL that
// hidesUserinfo (net/http takes the user name for the host and part of the
// password for the port; only a canceled or expired context is kept), and a
// cause that itself names a URL with credentials. Call it on the error as
// net/url or net/http returned it; a wrapped one is not changed.
func RedactURLError(err error) error {
	urlErr, ok := err.(*url.Error)
	if !ok {
		return err
	}
	clean := RedactURL(urlErr.URL)
	cause := urlErr.Err
	// With the scheme left out, "user:password@host" parses with the user name
	// as its scheme, and net/http quotes that scheme.
	quotesURL := urlErr.Op == "parse" || !strings.Contains(urlErr.URL, "://")
	switch {
	case quotesURL && clean != urlErr.URL:
		cause = errors.New("invalid URL")
	case hidesUserinfo(urlErr.URL):
		cause = contextCauseOnly(cause)
	case cause != nil:
		if text := Redact(cause.Error()); text != cause.Error() {
			cause = errors.New(text)
		}
	}
	return &url.Error{Op: urlErr.Op, URL: clean, Err: cause}
}

// contextCauseOnly returns the context error that cause matches, which quotes
// nothing, or a fixed error in its place.
func contextCauseOnly(cause error) error {
	for _, known := range []error{context.Canceled, context.DeadlineExceeded} {
		if errors.Is(cause, known) {
			return known
		}
	}
	return errors.New("invalid URL")
}

// RedactReply is Redact for text that a server sent, such as a reply body or an
// error message in it. Such text can be cut off anywhere, and can have been cut
// before it was put in JSON, so a URL may be the start of a password when the
// text or a double quote ends it before anything ends its host: everything
// after its "://" is masked. A complete URL with no path in those places is
// masked too, and so is one that a single quote ends. A URL may also have been
// cut after a /, ? or # in a password: see maskCutURLs. Quoted strings are also
// decoded, so that JSON escapes cannot hide a URL or its parts. The text need
// not be valid JSON.
func RedactReply(text string) string {
	// maskCutURLs runs on the finished result, so it can only mask more. Inside
	// redactReply, a string that it changed would be encoded again, and the pass
	// over the whole text could no longer mask across that string's escapes.
	return maskReplyCutURLs(redactReply(maskSplitPasswordsFirst(text)))
}

// redactReply is RedactReply without maskCutURLs.
func redactReply(text string) string {
	text = replaceJSONStrings(text, redactReply)
	// The text as a whole covers what is not in a whole string literal.
	return redactValues(openAuthorityPattern.ReplaceAllString(text, "${1}"+redactedPassword+"${2}"))
}

// maskReplyCutURLs applies maskSplitPasswords and maskCutURLs to the quoted
// strings in text, decoded, and then to text as a whole. A JSON escape can hide
// what splits a password, so the split ones are looked for again here.
func maskReplyCutURLs(text string) string {
	return maskCutURLs(maskSplitPasswords(replaceJSONStrings(text, maskReplyCutURLs)))
}

// maskCutURLs applies maskCutURL to each URL in text, a server's. Such a URL is
// cut off when the text or a quote, escaped or not, ends it. One with nothing
// after its authority that a single quote ends is masked even with an @.
func maskCutURLs(text string) string {
	return replaceURLs(text, func(start, end int, text string) string {
		token, after := text[start:end], text[end:]
		singleQuoted := strings.HasPrefix(after, "'")
		if singleQuoted {
			scheme, rest, _ := strings.Cut(token, "://")
			// Backslashes that end it may escape the quote after it.
			body, suffix := splitCutSuffix(rest)
			if body != "" && !strings.ContainsAny(strings.TrimRight(rest, `\`), "/?#") {
				return scheme + "://" + redactedPassword + suffix
			}
		}
		cut := singleQuoted || strings.TrimSpace(after) == "" || strings.HasPrefix(after, `"`)
		return maskCutURL(token, cut, true)
	})
}

// replaceURLs returns text with each URL in it replaced by what replace returns
// for the URL at text[start:end].
func replaceURLs(text string, replace func(start, end int, text string) string) string {
	if !strings.Contains(text, "://") {
		return text
	}
	var out strings.Builder
	done := 0 // the end of what has been written
	for _, span := range urlPattern.FindAllStringIndex(text, -1) {
		out.WriteString(text[done:span[0]])
		out.WriteString(replace(span[0], span[1], text))
		done = span[1]
	}
	out.WriteString(text[done:])
	return out.String()
}

// splitCutSuffix splits off the end of rest, a URL after its "://", the
// backslashes that may escape what follows it and an ellipsis that the sender
// added. Both stay when the URL is masked.
func splitCutSuffix(rest string) (body, suffix string) {
	body = strings.TrimRight(rest, `\`)
	for _, mark := range []string{"...", "…"} {
		if strings.HasSuffix(body, mark) {
			body = strings.TrimSuffix(body, mark)
			break
		}
	}
	return body, rest[len(body):]
}

// maskCutURL masks everything after the first "://" in token whose URL may hold
// the start of a password (see mayBeCutPassword). A token can hold more than one
// URL, as in "http://h.example/r?u=http://user:pa". cut reports that the token
// may have been cut off; an ellipsis that ends it shows that too.
func maskCutURL(token string, cut, reply bool) string {
	for from := 0; ; {
		i := strings.Index(token[from:], "://")
		if i < 0 {
			return token
		}
		from += i + len("://")
		body, suffix := splitCutSuffix(token[from:])
		ellipsis := strings.Trim(suffix, `\`) != ""
		if body != "" && mayBeCutPassword(body, cut || ellipsis, reply) {
			return token[:from] + redactedPassword + suffix
		}
	}
}

// mayBeCutPassword reports whether body, a URL after its "://", may be the start
// of userinfo. It never is with an @. It may be anywhere when mayHoldCutPassword
// matches. When the URL may be cut off, it also may be if:
//   - nothing ends its host, which may be a user name or token. In our own text
//     an IP address is let through.
//   - its authority has a colon and is not an IP address: "fake.user:12/pa" has
//     the shape of a host, port and path.
//   - a / may be in the user name (see colonAfterOddHost).
func mayBeCutPassword(body string, cut, reply bool) bool {
	if strings.Contains(body, "@") {
		return false
	}
	if mayHoldCutPassword(body) {
		return true
	}
	if !cut {
		return false
	}
	authority := authorityOf(body)
	isIP := ipAuthorityPattern.MatchString(authority)
	if !strings.ContainsAny(body, "/?#") {
		return reply || !isIP
	}
	if isIP {
		return false
	}
	return strings.Contains(authority, ":") || colonAfterOddHost(body)
}

// authorityOf returns rest, a URL after its "://", up to the end of its
// authority. A backslash ends it too, because in JSON it starts an escape.
func authorityOf(rest string) string {
	if i := strings.IndexAny(rest, `/?#\`); i >= 0 {
		return rest[:i]
	}
	return rest
}

// mayHoldCutPassword reports whether rest, a URL after its "://", may be
// "user:password" cut off before the @: it has no @, and its authority has a
// colon and is not plainly a host with a valid port (see hidesUserinfo for what
// is plainly a host).
func mayHoldCutPassword(rest string) bool {
	if strings.Contains(rest, "@") {
		return false
	}
	authority := authorityOf(rest)
	if !strings.Contains(authority, ":") {
		return false
	}
	match := plainHostPortPattern.FindStringSubmatch(authority)
	if match == nil {
		return true
	}
	if match[1] == "" {
		return false
	}
	_, err := strconv.ParseUint(match[1], 10, 16)
	return err != nil
}

// maskSplitPasswords handles a password that holds a space, quote, backtick, <
// or >, which ends the URL pattern early. When a URL may be "user:password" (see
// maySplitPassword) and an @ follows it, everything from its "://" to the last
// such @ is masked, so that what is left is read as userinfo and a host. The
// search stops at a line break or the next URL. The rest of the line is dropped
// instead when the masked text would hold a double quote, which may end a JSON
// string, or when another URL is attached to what follows the @.
func maskSplitPasswords(text string) string {
	if !strings.Contains(text, "://") || !strings.Contains(text, "@") {
		return text
	}
	var out strings.Builder
	done := 0 // the end of what has been written
	for _, span := range urlPattern.FindAllStringIndex(text, -1) {
		start, end := span[0], span[1]
		if start < done {
			continue
		}
		after := text[end:]
		limit := len(after)
		if i := strings.IndexAny(after, "\r\n"); i >= 0 {
			limit = i
		}
		next := strings.Index(after[:limit], "://")
		if next >= 0 {
			limit = next
		}
		at := strings.LastIndex(after[:limit], "@")
		if at < 0 {
			continue
		}
		for from := start; ; {
			i := strings.Index(text[from:end], "://")
			if i < 0 {
				break
			}
			from += i + len("://")
			if !maySplitPassword(text[from:end]) {
				continue
			}
			stop := end + at
			// Masking would also run the next URL into this one.
			joins := next >= 0 && !strings.ContainsAny(after[at:limit], " \t\"'`<>")
			if joins || strings.Contains(text[from:stop], `"`) {
				stop = len(text)
				if i := strings.IndexAny(text[from:], "\r\n"); i >= 0 {
					stop = from + i
				}
			}
			out.WriteString(text[done:from])
			out.WriteString(redactedPassword)
			done = stop
			break
		}
	}
	out.WriteString(text[done:])
	return out.String()
}

// maskSplitPasswordsFirst is maskSplitPasswords for text that is yet to be
// redacted, where the quotes and userinfo that show a split password are still
// there. It leaves a text with a key/value password alone, because masking could
// remove the quote that ends that password's value. Every caller runs
// maskSplitPasswords again on its result.
func maskSplitPasswordsFirst(text string) string {
	if strings.Contains(strings.ToLower(text), "password=") {
		return text
	}
	return maskSplitPasswords(text)
}

// maySplitPassword reports whether rest, a URL after its "://" that something
// ended, may be only the start of "user:password@host". Without an @, its
// authority has a colon and is not an IP address, or a / may be in the user name
// (see colonAfterOddHost). With an @, which the password itself may hold, a colon
// comes before it and what follows is not plainly a host.
func maySplitPassword(rest string) bool {
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		return strings.Contains(rest[:at], ":") && !plainHostPortPattern.MatchString(authorityOf(rest[at+1:]))
	}
	authority := authorityOf(rest)
	if strings.Contains(authority, ":") {
		return !ipAuthorityPattern.MatchString(authority)
	}
	return colonAfterOddHost(rest)
}

// colonAfterOddHost reports whether rest, a URL after its "://", has a host that
// is not plainly one and a colon after it, which may be a / in a user name, as in
// "domain/user:password".
func colonAfterOddHost(rest string) bool {
	authority := authorityOf(rest)
	return !strings.Contains(authority, ":") && !plainHostPortPattern.MatchString(authority) &&
		strings.Contains(rest[len(authority):], ":")
}

// replaceJSONStrings returns text with redact applied to what each JSON string
// literal in it encodes.
func replaceJSONStrings(text string, redact func(string) string) string {
	return jsonStringPattern.ReplaceAllStringFunc(text, func(literal string) string {
		return redactJSONString(literal, redact)
	})
}

// redactJSONString applies redact to the string that literal encodes, which may
// hold JSON itself. A literal with nothing to redact, or that does not decode,
// is returned as it is.
func redactJSONString(literal string, redact func(string) string) string {
	var decoded string
	if json.Unmarshal([]byte(literal), &decoded) != nil {
		return literal
	}
	clean := redact(decoded)
	if clean == decoded {
		return literal
	}
	var out strings.Builder
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(clean) != nil {
		return `"` + redactedPassword + `"`
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// Redact returns text with RedactURL applied to every URL in it and the
// password of any key/value DSN and any provider API key (sk-…) masked. It also
// masks what may be a password that RedactURL cannot see: one that a space or
// quote splits (see maskSplitPasswords), and one cut off before its @ (see
// mayBeCutPassword). Here a URL may be cut off when an ellipsis ends it, or when
// it ends a text that holds more than the URL. A text that is only a URL is
// taken to be a whole value, such as a configured endpoint; text that a server
// sent goes through RedactReply. The log handler applies Redact to every message
// and field value, so an error that quotes a configured endpoint, database URL
// or API key does not reach a log destination with its credentials.
func Redact(text string) string {
	text = maskSplitPasswords(redactValues(maskSplitPasswordsFirst(text)))
	// The cut-off rules run on the finished result, so they can only mask more.
	return replaceURLs(text, func(start, end int, text string) string {
		cut := strings.TrimSpace(text[end:]) == "" && strings.TrimSpace(text[:start]) != ""
		return maskCutURL(text[start:end], cut, false)
	})
}

// redactValues is Redact for what shows in whole: URLs, key/value passwords and
// API keys.
func redactValues(text string) string {
	if strings.Contains(text, "sk-") {
		text = apiKeyPattern.ReplaceAllString(text, "${1}sk-"+redactedPassword)
	}
	if strings.Contains(text, "://") {
		text = urlPattern.ReplaceAllStringFunc(text, RedactURL)
	}
	if strings.Contains(strings.ToLower(text), "password=") {
		text = keywordPasswordPattern.ReplaceAllString(text, "${1}="+redactedPassword)
	}
	return text
}
