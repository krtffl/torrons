# Screens and motion

## Sizes to design and check

| width | what it stands for |
|---|---|
| 320px | the narrowest. Nothing may scroll sideways, except a long row of filters and the knockout |
| 390px | a phone. Design this one first |
| 768px | a tablet standing up. The header has the least room here |
| 1024px | the first width with «vota» beside a page to read |
| 1440px | a desktop. The page stops growing at 1200px |

## Where the layout changes

| width | what changes |
|---|---|
| under 380px | smaller drawings and names in a duel; the price goes under the name in a ranking |
| under 760px | a phone. The menu goes to the foot, the two torrons of a duel go one over the other, margins go from 40 to 20px |
| 760 to 823px | the mark leaves the header, and the name stays |
| under 900px | a ranking stops being a table and each row becomes a small card. The page of a torró goes to one column |
| under 1024px | duel cards get smaller; the side column of a page to read goes away |

There are no other widths. Use one of these.

On a phone, leave 68px free at the foot for the menu. The page already does it, if you do not fix anything to the foot yourself.

When the page is printed, the menus, the footer and the share buttons go away.

## Sizes of letters

The names and sizes are in the values of this guide. Each is written in its rule in `public/css/site.css`, and `docs/style-guide/guide.json` says in which. Large titles grow with the screen: `clamp(36px, 6vw, 72px)` means never under 36, never over 72.

Use one of them for the same job. Nothing under 12px.

## Motion

Almost nothing moves, and only to answer a tap.

| what moves | how long | token |
|---|---|---|
| after a pick, the other card fades | 0.28s | `dur-slow` |
| the edge of a card turns burgundy | 0.12s | `transition-fast` |

- A vote waits a quarter of a second before it leaves, so that the person sees what they picked. It is `delay:250ms` in the duel card.
- «Copiat!» stays two seconds.
- Buttons, chips and pages change at once.
- For readers who ask their device for less motion, everything changes at once.
- The line over a duel keeps its height when it is empty. That way the cards never move under a finger.

## Layers

| layer | what is there |
|---|---|
| `tab-bar-layer` | the phone menu, over the page |
| `skip-link-layer` | «salta al contingut», over everything, only with the keyboard |

There are no windows over the page. A new one needs dídac's yes.

## Keyboard and screen readers

- In a duel, tab goes to each card and enter picks it. After the vote the focus goes to the first card of the next duel.
- The result of a vote is read aloud, because the line that says it is a live region.
- A ranking is a real table, also when it looks like cards on a phone.
- The burgundy ring marks the focus. On burgundy and brown it is cream. It is set once in `site.css`: do not write it again.

## Without scripts

Everything can be read and searched. Voting needs scripts, and the page says so. A long ranking shows all its rows, because the button that folds it is made by the script.
