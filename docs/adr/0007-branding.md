# ADR-0007: Default look and branding

- **Status:** accepted; credit placement amended by ADR-0009; palette replaced by ADR-0021
- **Date:** 2026-12-19
- **Deciders:** project owner

## Decision
- Every install uses BRQ colours by default, without the BRQ logo on events. Hosts add their own logo and colours.
- A small "Made by Brq.ae" credit appears in the settings and on the project page.
- A custom theme picker in the admin area is wanted. Its design is still to be discussed, including when it ships.

## Palette, confirmed on brq.ae
- Deep purple #1A102E, card purple #2D1B4E, purple #6B21A8, pink #E62E8A, light pink #F472B6.
- Buttons with white text use #D6247D, because #E62E8A with white reaches only 4.1:1 contrast and the minimum is 4.5:1.
- Answer options keep four distinct colours plus letters, so they never rely on brand colours or colour alone.
- Big screen font: Cairo, bundled with the app. Phones use their own system font for speed.
