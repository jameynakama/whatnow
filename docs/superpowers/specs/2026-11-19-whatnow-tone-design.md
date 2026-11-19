# Tone from the user's style, and a fairer day summary

## Why

The goodnight message could read as patronizing: "you did x and y, a through e rolled, and that's
ok, a small steady day." Two causes:

- The summary sees only a done list and an unfinished list. Its prompt asked for "what slipped,"
  and the model read effort from task counts. But the list is a partial record: people don't log
  everything, and big tasks span days, so a rolled-over task may have had a full day's work.
- Tone words in the core prompts ("warm," "kind," "gently," "no guilt") outrank the user's style,
  since core instructions win over the style layer. A user's "cleverly mean drill sergeant" got
  softened into consolation.

## Goals

- The summary and goodnight never judge effort or call a day small from task counts. Unfinished
  is still open, not a shortfall.
- The user's style sets tone everywhere it's applied: plan, what-now, review, chat, goodnight.
- Users who never set a style keep today's warm, direct voice.

Non-goals: new inputs at wrap-up (no "how'd it go?" field; it adds friction). Anti-goal: a core
rule that still forces a tone over the user's style.

## Approaches

- **Prompt change only** (picked): reword the prompts. Cheap, adds no friction. The model still
  can't credit work it can't see, but it stops judging it.
- **Add a "how'd today go?" field at wrap-up**: lets the summary credit real effort, at the cost
  of one more box at the end of the day. Rejected for now.

## Design

- `Persona` drops "warm and direct": it keeps what the assistant does and that it pays attention
  to how they feel about their work. No tone.
- `Settings.Tone()` returns `Style`, or `"Warm and direct."` when `Style` is empty. Every
  `prompt.System` caller that passes the style uses it. Cleanup still passes no style; it only
  turns notes into tasks.
- Tone words leave the core prompts: what-now loses "kind"; review loses "gently," "kind," and
  "no guilt"; goodnight loses "kind, not clinical" and "without guilt." No-guilt is tone: a style
  that wants to rib the user about what rolled over may.
- `summaryInstructions`: covers what got done, what's left and what they decided about it,
  and how they seemed. States that the task list is partial and an unfinished task may have had
  a full day's work, and never to judge effort or how the day went from task counts. Factual; no
  style layer.
- `reflectionInstructions`: notice what got done and what's moving; unfinished work isn't a
  shortfall, so don't console them about it or call the day small or light.

## Testing

A test for `Tone()`: default when empty, the user's style when set. Planner and agent tests with
an empty style assert the default reaches the what-now, goodnight, and chat prompts, so a caller
that reads `Style` directly fails. Prompt wording isn't testable with the fake model; check it by
wrapping a real day locally.
