import { craftOptionLabel, projectProgress } from '../../lib/crafting';
import type { SheetCrafting } from '../../api/types';

export function CraftSection({ crafting }: { readonly crafting: SheetCrafting }) {
  return <section aria-label="Crafting" className="space-y-2 wrap-break-word">
    <h3 className="font-heading text-gold">Crafting</h3>
    <p>Campaign day {crafting.day}.</p>
    {!!crafting.projects.length && <ul aria-label="Crafting projects" className="space-y-2">{crafting.projects.map(project => <li key={project.id}>
      <p>{project.name}: {projectProgress(project)}.</p>
      <p className="text-pewter">Started day {project.started_day} · {project.participants.join(', ')}{!!project.workdays.length && ` · worked day ${project.workdays.join(', ')}`}</p>
    </li>)}</ul>}
    <ul aria-label="Crafting options">{crafting.options.map(option => <li key={option.product}>{craftOptionLabel(option)}{option.unavailable && <small className="block text-pewter">{option.unavailable}</small>}</li>)}</ul>
    {crafting.rulings?.map((ruling, index) => <p key={index}>GM ruling for {ruling.product}: {ruling.text}.</p>)}
    <p className="text-sm text-pewter">Start a project or record a workday from the action menu. A start pays its cost once, with no refund. A workday is 8 hours on a day the campaign clock has reached, and recording it does not advance the clock.</p>
  </section>;
}
