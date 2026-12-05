# TIDED icon motion

## Current product context — 2026-11-18

Reported by the 2026-11-14 desktop session: the main UI uses a flat animated shark colored by
the selected theme; the Dock follows the approved free/subscribed artwork below. Original plum,
Lilac and Sea glass are color choices, independent of layout. Premium remains a local icon
preview, not billing or an established future product tier. The off icon describes the closed
application; it does not establish that background keeper work has stopped.

**Design note:** preserve the shark as a small recognizable delight, keep health and
activity readable without motion, and do not use a theme or wave as the sole signal of access,
success or failure. Future wave meanings need an explicit mapping before implementation.
The desktop companion lives outside the open keeper repository
([DR-003](../../docs/decisions/DR-003-open-source-scope-and-contracts.md)); the dated artwork approvals below
remain the historical icon motion record.

## Approved states

Reported — maintainer design approval, 2026-11-10:

| State | Appearance | Motion |
| --- | --- | --- |
| Off | Porcelain tile, plum shark | Still |
| Active, free | Plum tile, white shark | Approved tail shake; no water or wave |
| Active, subscribed | Plum glass tile, white shark | Approved tail shake plus **Silk sweep** |

The free state keeps the same lively shark as the subscribed state. The wave distinguishes
the subscribed appearance; its absence does not mean that a free account is inactive.

Open [icon-states.html](icon-states.html) for the saved preview. Use **Icon state** to compare
all three states and **Replay** to start a motion immediately.
[icon-states.fragment.html](icon-states.fragment.html) is the editable source.

Verified — source comparison and browser preview, 2026-11-10: the source preserves the approved body-to-tail bend and Silk sweep
geometry. Both run on the same 6.2-second cycle, with a short motion followed by a quiet rest.
The water moves for about 1.44 seconds; the shark settles by 1.66 seconds. Reduced-motion
preference starts the preview still, and an explicit Play or Replay allows inspection.

Verified — `node --check` passed for all three editable previews. Browser checks confirmed the
free tail motion with hidden water, off controls disabled with the mark at rest, and subscribed
motion with visible water. No browser warnings or errors were reported during those checks.

Scope: this folder retains the design sources and standalone previews. The selected motion is
also implemented in the separate desktop preview's native macOS Dock icon and appearance menu.
The desktop selection is a local preview setting; billing, account entitlement, and daemon
status are not connected to it.

## Future UX concepts

Reported — maintainer proposal, 2026-11-10: different waves could indicate different things.
Preserve these motions for future status or activity design. Specific meanings remain unassigned.

| Concept | Motion | Design status |
| --- | --- | --- |
| Rolling swell | One broad crest travels through the glossy surface | Future UX idea |
| Silk sweep | The whole S-curve flows from side to side | Selected subscribed appearance |
| Tidal lift | The surface rises, rolls, and settles together | Future UX idea |
| Early glass ripple | A smaller traveling ripple with an echo | Historical exploration; feedback favored larger, broader waves |
| Tail shake | Body bends into two quick tail beats, then rests | Approved for both active account tiers |

- [Water studies](concepts/water-studies.html): Rolling swell, Silk sweep, Tidal lift, and the
  approved tail shake, shown separately. [Editable source](concepts/water-studies.fragment.html).
- [Early ripple](concepts/early-ripple.html): the earlier ripple and tail study.
  [Editable source](concepts/early-ripple.fragment.html).
- [Original icon concepts](concepts/icon-concepts.png): Plum, Porcelain, and Tide glass artwork.

The concept previews preserve their original exploration behavior. The approved state mapping
above and `icon-states.fragment.html` take precedence over those historical previews.

Future design constraint: define any wave-to-status mapping explicitly before implementing it;
retain a readable status label so motion is optional.
