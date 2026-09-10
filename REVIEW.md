# Implemented UI and rich-text changes

- **File:** @web/src/App.tsx — Rename the `people` navigation label to
  “Stakeholders” and move it from Run to Build; keep the route key unchanged to
  avoid breaking existing deep links.
- **File:** @web/src/TimelinePanel.tsx — Reorder the Schedule view selector to
  Manage, Agenda, Gantt, Calendar.
- **File:** @web/src/UseCasesPanel.tsx — The three Use Case narrative fields
  currently use plain textareas; convert them to the existing `ProseField`.
- **File:** @internal/store/content.go — Use Case writes currently store prose
  without server-side sanitization; sanitize all three narrative fields on
  create and update.
- **File:** @web/src/RunPanel.tsx — Meeting notes are plain text in the Manage
  view even though delivered demo notes reach the PDF.
- **File:** @web/src/TimelinePanel.tsx — Meeting notes have a second plain-text
  editor in the Schedule sheet.
- **File:** @web/src/SeriesGroup.tsx — Meeting notes have a third plain-text
  editor for recurring occurrences.
- **File:** @internal/store/runpoc.go — Meeting-note updates currently store
  unsanitized text; sanitize before persistence.
- **File:** @web/src/QuestionsPanel.tsx — Question context is already rich text,
  but the answer remains a plain textarea.
- **File:** @internal/store/questions.go — Question context and answers are
  already sanitized server-side.
- **File:** @internal/report/pdf.go — Requirement descriptions already use the
  rich-text PDF renderer. Use Case narratives, meeting notes, question context,
  and question answers currently use plain `MultiCell`, so stored HTML would
  print as markup unless these call sites switch to `writeProse`.

- **File:** @web/src/Comments.tsx — Comments now use the rich editor and render
  through `Prose`.
- **File:** @web/src/Scorecard.tsx — The optional sign-off note now uses the rich
  editor and renders through `Prose`.
- **File:** @internal/store/scorecard.go — Comment HTML is sanitized before
  persistence.
- **File:** @internal/store/signoff.go — Sign-off note HTML is sanitized before
  the immutable sign-off row is inserted.

`additional_notes` is now rich text in the Use Case editor but remains absent
from the PDF, preserving the report’s existing content rather than silently
adding a new section.

## Stakeholder Team mapping

- **File:** @internal/db/migrations/00022_stakeholder_teams.sql — Adds one
  optional, POC-scoped Team assignment per stakeholder; deleting the Team
  clears the assignment without deleting the stakeholder.
- **File:** @internal/store/stakeholders.go — Validates that assigned Teams
  belong to the same engagement.
- **File:** @web/src/StakeholdersPanel.tsx — Adds a Team dropdown to stakeholder
  creation and editing. The mapping is app-only and is not added to the PDF.

## Schedule meeting sheet

- **File:** @web/src/TimelinePanel.tsx — The shared Agenda, Gantt, and Calendar
  meeting sheet now includes the existing attendance editor. Recurring sessions
  receive the nearest earlier occurrence for “Same as last session.”
