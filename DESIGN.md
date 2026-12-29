# Visual system

Fonts and colours were read from the loaded page of insiderone.com (computed styles, December 2026). The logo is not used.

| Role | Value | Source |
|---|---|---|
| Headings | Red Hat Display | site headings |
| Text | Figtree | site body text |
| Ink | `#261A28` | site text colour |
| Ground | `#EFEBE4` | site light background |
| Surface | `#FAFAFA` | site card and button background |
| Night | `#18181B` | site dark background |
| Red | `#F4482B`, `#FF6126`, `#E92E2F` | site accent and gradient |
| Mint | `#50E9C3` | site secondary accent |

## Rules

- White text on the brand orange only reaches 3.0:1 contrast, so the CTA is a darker version of the same gradient (`#D93A1C` → `#C9252B`, at least 4.5:1). Red text is `#C4311A`.
- The red gradient is used only for the main action and for the dark band that opens every page, like the hero of the site: a light heading on night with a red glow in the top right corner. White actions go on the band, never red on red.
- Content sits on the sand ground in light panels with a 22 px radius. Icons are line icons on a 24 px grid, from `Icon.tsx`.
- Dark surfaces mark approval and what follows it: the approval bar, the panel of a scheduled campaign and the delivery panel. Cancelling a schedule is a quiet outlined button there, not a red one.
- The sending time is chosen inside the approval bar, next to the button it changes, with the time zone written out.
- Several versions of the copy (language, A/B variant) are a row of buttons above the editor. Each shows how many people get it and, in red text, whether a problem blocks approval. The chosen one has a thicker ink border, not only another colour.
- Options of a brief (language mode, A/B test) are plain radio buttons and checkboxes under the text, so the default needs no decision.
- Mint means "sent", and only on dark backgrounds. Its counterpart on light ones is `#17A684`.
- A campaign status is a pill with an icon and its name: mint = completed, amber = needs input, coral = awaiting approval, dark outline = scheduled, dark = sending, sand = preparing, red outline = could not prepare. Status is never shown by colour alone.
- Motion only communicates state and is turned off by `prefers-reduced-motion`.
- Fonts come from an npm package; there are no external requests.
