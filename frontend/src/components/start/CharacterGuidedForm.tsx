import { type ChangeEvent, type FormEvent, useMemo, useState } from 'react';

import type { CreationCatalogue } from '../../api/types';
import { classCreation, prunePicks, speciesCreation, unfinishedPicks, type CreationPicks as Picks } from '../../lib/creationChoices';
import { CreationPicks } from './CreationPicks';

export interface CharacterGuidedFormData {
  readonly name: string;
  readonly race: string;
  readonly class: string;
  readonly background: string;
  readonly alignment: string;
  // The species' and the class's own choices, in Crunch mode.
  readonly picks?: Picks;
}

export interface CharacterGuidedFormProps {
  readonly value: CharacterGuidedFormData;
  readonly onChange: (value: CharacterGuidedFormData) => void;
  readonly onSubmit: (value: CharacterGuidedFormData) => void;
  readonly onBack?: () => void;
  readonly isSubmitting?: boolean;
  readonly errorMessage?: string | null;
  readonly continueLabel?: string;
  readonly backLabel?: string;
  // What Crunch creation offers. Without it the form takes any D&D-style
  // description.
  readonly catalogue?: CreationCatalogue;
}

type CharacterGuidedField = Exclude<keyof CharacterGuidedFormData, 'picks'>;
type CharacterGuidedErrors = Partial<Record<CharacterGuidedField | 'picks', string>>;

interface SelectFieldConfig {
  readonly key: Exclude<CharacterGuidedField, 'name'>;
  readonly label: string;
  readonly placeholder: string;
  readonly options: readonly string[];
}

// The server's limit, counted in code points as the server counts it.
const MAX_CHARACTER_NAME_LENGTH = 64;

const CHARACTER_RACE_OPTIONS = [
  'Human',
  'Elf',
  'Dwarf',
  'Halfling',
  'Gnome',
  'Half-Elf',
  'Half-Orc',
  'Tiefling',
  'Dragonborn',
] as const;

const CHARACTER_CLASS_OPTIONS = [
  'Barbarian',
  'Bard',
  'Cleric',
  'Druid',
  'Fighter',
  'Monk',
  'Paladin',
  'Ranger',
  'Rogue',
  'Sorcerer',
  'Warlock',
  'Wizard',
] as const;

const CHARACTER_BACKGROUND_OPTIONS = [
  'Acolyte',
  'Charlatan',
  'Criminal',
  'Entertainer',
  'Folk Hero',
  'Guild Artisan',
  'Hermit',
  'Noble',
  'Outlander',
  'Sage',
  'Sailor',
  'Soldier',
  'Urchin',
] as const;

const CHARACTER_ALIGNMENT_OPTIONS = [
  'Lawful Good',
  'Neutral Good',
  'Chaotic Good',
  'Lawful Neutral',
  'True Neutral',
  'Chaotic Neutral',
  'Lawful Evil',
  'Neutral Evil',
  'Chaotic Evil',
] as const;

const SELECT_FIELDS: readonly SelectFieldConfig[] = [
  {
    key: 'race',
    label: 'Race',
    placeholder: 'Choose a race',
    options: CHARACTER_RACE_OPTIONS,
  },
  {
    key: 'class',
    label: 'Class',
    placeholder: 'Choose a class',
    options: CHARACTER_CLASS_OPTIONS,
  },
  {
    key: 'background',
    label: 'Background',
    placeholder: 'Choose a background',
    options: CHARACTER_BACKGROUND_OPTIONS,
  },
  {
    key: 'alignment',
    label: 'Alignment',
    placeholder: 'Choose an alignment',
    options: CHARACTER_ALIGNMENT_OPTIONS,
  },
] as const;

function validateGuidedCharacter(value: CharacterGuidedFormData, catalogue: CreationCatalogue | undefined): CharacterGuidedErrors {
  const errors: CharacterGuidedErrors = {};

  if (value.name.trim().length === 0) {
    errors.name = 'Required';
  } else if ([...value.name.trim()].length > MAX_CHARACTER_NAME_LENGTH) {
    errors.name = `Use ${MAX_CHARACTER_NAME_LENGTH} characters or fewer`;
  }

  for (const field of SELECT_FIELDS) {
    if (value[field.key].trim().length === 0) {
      errors[field.key] = 'Choose one';
    }
  }

  if (catalogue && value.class) {
    const missing = unfinishedPicks(catalogue, value, value.picks ?? {});
    if (missing.length > 0) {
      errors.picks = `Finish your ${value.race} ${value.class} choices: ${missing.map(pick => pick.label).join(', ')}.`;
    }
  }
  return errors;
}

function fieldHasValue(value: string): boolean {
  return value.trim().length > 0;
}

export function CharacterGuidedForm({
  value,
  onChange,
  onSubmit,
  onBack,
  isSubmitting = false,
  errorMessage,
  continueLabel = 'Continue to confirmation',
  backLabel = 'Back',
  catalogue,
}: CharacterGuidedFormProps) {
  const [fieldErrors, setFieldErrors] = useState<CharacterGuidedErrors>({});

  const errorCount = useMemo(() => Object.values(fieldErrors).filter(Boolean).length, [fieldErrors]);

  function updateField<Key extends CharacterGuidedField>(key: Key, nextValue: CharacterGuidedFormData[Key]) {
    const next = { ...value, [key]: nextValue };
    if (catalogue && key === 'class') {
      // Each class suggests a background, which the player can change.
      const suggested = catalogue.backgrounds.find((entry) => entry.id === classCreation(catalogue, next.class)?.background);
      next.race = next.race || 'Human';
      next.background = next.background || (suggested?.name ?? '');
    }
    if (catalogue && key !== 'name' && key !== 'alignment') {
      // Another class starts its own choices over and keeps the species'.
      const ofSpecies = speciesCreation(catalogue, next.race)?.picks.map((pick) => pick.field) ?? [];
      const kept = Object.entries(next.picks ?? {}).filter(([field]) => key !== 'class' || ofSpecies.includes(field));
      onChange({ ...next, picks: prunePicks(catalogue, next, Object.fromEntries(kept)) });
    } else {
      onChange(next);
    }

    if (fieldErrors[key] && fieldHasValue(String(nextValue))) {
      setFieldErrors((current) => {
        const nextErrors = { ...current };
        delete nextErrors[key];
        return nextErrors;
      });
    }
  }

  function optionsFor(field: SelectFieldConfig): readonly string[] {
    if (!catalogue) return field.options;
    switch (field.key) {
      case 'race': return catalogue.species.map((entry) => entry.name);
      case 'class': return catalogue.classes.map((entry) => entry.name);
      case 'background': return catalogue.backgrounds.map((entry) => entry.name);
      case 'alignment': return catalogue.alignments.map((entry) => entry.name);
    }
  }

  function handleNameChange(event: ChangeEvent<HTMLInputElement>) {
    updateField('name', event.target.value);
  }

  function handleSelectChange(field: Exclude<CharacterGuidedField, 'name'>) {
    return (event: ChangeEvent<HTMLSelectElement>) => {
      updateField(field, event.target.value);
    };
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    const nextErrors = validateGuidedCharacter(value, catalogue);
    setFieldErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) {
      return;
    }

    onSubmit({
      ...value,
      name: value.name.trim(),
    });
  }

  return (
    <div className="game-hud-panel game-hud-panel-setup deco-corners deco-pattern border-2 border-sapphire/30 bg-charcoal p-6">
      <div className="mb-6 space-y-2">
        <p className="font-heading text-sm font-semibold uppercase tracking-[0.2em] text-sapphire">Step 5 · Guided character</p>
        <h2 className="font-heading text-2xl font-semibold uppercase tracking-wide text-champagne">Build your adventurer</h2>
        <p className="max-w-2xl text-sm leading-6 text-champagne/70">
          Choose a name, {catalogue ? 'species' : 'race'}, class, background and alignment. You can review everything on the next step.
        </p>
        {catalogue ? (
          <ul className="list-disc space-y-1 pl-5 text-sm leading-6 text-gold">
            {catalogue.notes.map((note) => <li key={note}>{note}</li>)}
          </ul>
        ) : null}
      </div>

      <form className="space-y-6" onSubmit={handleSubmit} noValidate>
        {errorCount > 0 ? (
          <div className="border border-ruby/40 bg-ruby/10 px-4 py-3 text-sm text-ruby">
            Fix {errorCount} {errorCount === 1 ? 'field' : 'fields'} to continue.
          </div>
        ) : null}

        {errorMessage ? (
          <div className="border border-ruby/40 bg-ruby/10 px-4 py-3 text-sm text-ruby">
            {errorMessage}
          </div>
        ) : null}

        <div className="grid gap-6 md:grid-cols-2">
          <label className="space-y-2 md:col-span-2">
            <span className="text-sm font-medium text-champagne/80">Character name</span>
            <input
              type="text"
              aria-label="Character name"
              value={value.name}
              onChange={handleNameChange}
              aria-invalid={fieldErrors.name ? 'true' : 'false'}
              aria-describedby={fieldErrors.name ? 'character-guided-name-error' : undefined}
              className="w-full border-2 border-sapphire/20 bg-obsidian px-4 py-3 text-sm text-champagne transition-all duration-200 placeholder:text-pewter/60 focus:border-sapphire focus:outline-none focus:ring-2 focus:ring-sapphire/40"
              placeholder="Aela Nightwind"
              autoComplete="off"
            />
            {fieldErrors.name ? (
              <p id="character-guided-name-error" className="text-sm text-ruby">
                {fieldErrors.name}
              </p>
            ) : (
              <p className="text-xs text-pewter">Required.</p>
            )}
          </label>

          {SELECT_FIELDS.map((field) => {
            const errorId = `character-guided-${field.key}-error`;
            const selectedValue = value[field.key];
            const fieldError = fieldErrors[field.key];
            const species = catalogue && field.key === 'race';
            const label = species ? 'Species' : field.label;

            return (
              <label key={field.key} className="space-y-2">
                <span className="text-sm font-medium text-champagne/80">{label}</span>
                <select
                  value={selectedValue}
                  aria-label={label}
                  onChange={handleSelectChange(field.key)}
                  aria-invalid={fieldError ? 'true' : 'false'}
                  aria-describedby={fieldError ? errorId : undefined}
                  className="w-full border-2 border-sapphire/20 bg-obsidian px-4 py-3 text-sm text-champagne transition-all duration-200 focus:border-sapphire focus:outline-none focus:ring-2 focus:ring-sapphire/40"
                >
                  <option value="" disabled>
                    {species ? 'Choose a species' : field.placeholder}
                  </option>
                  {optionsFor(field).map((option) => (
                    <option key={option} value={option}>
                      {option}
                    </option>
                  ))}
                </select>
                {fieldError ? (
                  <p id={errorId} className="text-sm text-ruby">
                    {fieldError}
                  </p>
                ) : null}
              </label>
            );
          })}
        </div>

        {catalogue && (value.race || value.class) ? (
          <CreationPicks catalogue={catalogue} origin={value} picks={value.picks ?? {}}
            onChange={(picks) => {
              onChange({ ...value, picks });
              setFieldErrors((current) => ({ ...current, picks: undefined }));
            }} />
        ) : null}
        {fieldErrors.picks ? <p role="alert" className="text-sm text-ruby">{fieldErrors.picks}</p> : null}

        <div className="flex flex-col gap-3 border-t-2 border-sapphire/30 pt-6 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-sm text-pewter">The next step reviews both the campaign pitch and this character build.</p>
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
            {onBack ? (
              <button
                type="button"
                onClick={onBack}
                disabled={isSubmitting}
                className="hud-btn hud-text-button inline-flex items-center justify-center border border-sapphire/30 px-4 text-sm font-semibold uppercase tracking-wide text-champagne transition hover:border-sapphire hover:text-gold focus:outline-none focus:ring-2 focus:ring-sapphire focus:ring-offset-2 focus:ring-offset-obsidian disabled:cursor-not-allowed disabled:border-sapphire/10 disabled:text-pewter"
              >
                {backLabel}
              </button>
            ) : null}
            <button
              type="submit"
              disabled={isSubmitting}
              className="hud-btn hud-text-button inline-flex items-center justify-center bg-sapphire px-5 text-sm font-semibold uppercase tracking-wide text-champagne transition hover:bg-sapphire-light focus:outline-none focus:ring-2 focus:ring-sapphire focus:ring-offset-2 focus:ring-offset-obsidian disabled:cursor-not-allowed disabled:bg-charcoal disabled:text-pewter"
            >
              {isSubmitting ? 'Saving character…' : continueLabel}
            </button>
          </div>
        </div>
      </form>
    </div>
  );
}
