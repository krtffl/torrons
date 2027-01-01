# torro.cat

torro.cat is torrorèndum: two torrons, one tap, and a ranking made by whoever votes. Torró is the almond bar that people in Spain eat at christmas. The site should feel like the end of a christmas meal, when everyone at the table defends their favourite.

**New here?** Read «Start here» first: how to run the site, how a change goes live, and who says yes. Then «What already exists». The rules that every site shares (accessibility, privacy, lowercase, what «done» means) are in [Shared site rules](https://claude.ai/artifact/9NaxVSYJJ3Xr5zEiYyuXjH).

| part | what it answers |
|---|---|
| This page | how the site looks and speaks, and why |
| Start here | how to run it, release it and get a yes |
| What already exists | features, what is stored, what the server does, what is settled and what is open |
| Every page | what each page is for |
| Every piece | which piece to use, and when not to |
| Screens and motion | sizes, where the layout changes, what moves |
| Checklists | adding a page, a feature or a torró; changing a design value; a new year's vote |
| Looking after it | what runs by itself, what breaks, dates to watch |

The words and values live in the code, in `docs/style-guide/`, and a check on GitHub fails when they no longer match the site. This guide describes the version that goes live after the vote closes, from 7 January 2027. The pictures were taken from it on 2026-12-28.

The votes, places and winners in the pictures are made up to fill the pages. They say nothing about any real torró.

## 1. What it is

- **For:** anyone who eats torró at christmas and has an opinion, and anyone about to buy one.
- **Promise:** a ranking no brand pays for, that says how sure it is.
- **Personality:** warm and playful. The vote is serious; the site is not.
- **Always visible:** «projecte de fans independent, sense relació amb cap marca», at the foot of every page.

Four things make it torrorèndum: the cream and burgundy, the large serif letters, the drawn bar of torró and the duel, which is two torrons side by side.

## 2. Logo

The mark is a t that grows like an almond branch. Two leaves make its crossbar and the stem holds an almond. dídac chose it in December 2026. The name, torrorèndum, stands beside it in Young Serif: torró and referèndum, a vote about torró.

- In the header and the footer the mark is 40px, always with the name.
- On cream or on the card colour the t is burgundy. As an icon, on phones and in browser tabs, it is cream on a burgundy square.
- Under 48px on its own, as in a browser tab, use the simpler drawing without the lines inside.
- Between 760 and 823px wide the header shows only the name, to make room for the menu.
- Never use a maker's logo, packaging or colours as if they were ours. The old icon was the logo of a real company, and this one replaces it.

See the BlockLogo card for the files.

## 3. Voice

- Catalan, and informal: «quin t'agrada més?», «vota».
- A few pages are also in spanish, for those who search in it. Product names stay as their maker writes them.
- Everything the reader sees is lowercase. The site does it by itself: write correct text with its capitals. What someone types keeps its own.
- One sentence, one style. Never bold, colour or enlarge part of a sentence.
- A figure says what it means: «duels que guanyaria, de cada 10».
- Never say the vote is blind. The brand is always in sight.
- Don't mock a brand or a buyer. The ranking already says enough.

## 4. Colour

Cream page, brown text, one burgundy. Light only.

- **Burgundy is voting, winning and where you are.** The main button, «vs», the bars, the places, the winner's card, the current place in the menu and the focus ring. Small icons may use it. On burgundy and brown the ring is cream.
- **A chosen filter is brown.** That way it does not look like the next thing to press.
- The colours of the drawings belong to the torró. They are never used for the page.
- There is no green for success or red for errors. Words say it.

Contrast says how clearly text stands out from what is behind it: normal text needs 4.5 or more, large text 3.

| pair | contrast | use for |
|---|---|---|
| `text` on `background` | 14.3:1 | text |
| `text` on `card` | 15.8:1 | text |
| `text` on `surface` | 13.2:1 | text |
| `text-light` on `background` | 5.8:1 | text |
| `text-light` on `card` | 6.4:1 | text |
| `text-light` on `surface` | 5.3:1 | text |
| `competition` on `card` | 9.9:1 | text |
| `competition` on `background` | 8.9:1 | text |
| `competition-contrast` on `competition` | 9.7:1 | text |
| `competition-contrast` on `competition-dark` | 13.9:1 | text |
| `competition-contrast` on `text` | 15.5:1 | text |
| `chip-border` on `background` | 3.6:1 | large text and lines only |
| `chip-border` on `card` | 4.0:1 | large text and lines only |

## 5. Type

- **Young Serif:** titles, brands in a duel, places and large figures. One weight.
- **Instrument Sans:** everything else, in 400, 500 and 600.
- A paragraph is at most 640px wide, or 760px in the guides. Nothing is under 12px.

## 6. Space and shape

- Flat: no shadows and no gradients.
- Cards have 14px corners. Buttons, chips and fields are full pills. The two cards of a duel, the types and the rows of a list are pressed whole.
- Everything you can press is at least 44px in both directions. Links inside a paragraph follow the text.
- On a phone the menu is at the bottom and the vote buttons are within reach of the thumb.
- Only the cards of a duel move, for about a quarter of a second or less.

## 7. Pictures and icons

- **The bar of torró:** drawn, one per type, always the same shape in its own colours.
- **Photos:** only on the page of a torró. Many products have none, and they show the drawing.
- **In a duel:** never a photo against a drawing. The one with the photo would win.
- Icons are thin lines with round ends: search, vota, rànquings, marques, el meu. In the phone menu they always have their word.

## 8. Do and don't

- Do let people vote at once. Don't ask for a sign up.
- Do say «provisional» under 20 duels, and «empat tècnic» when it is one. Don't name a winner that is not one.
- Do compare torrons of the same type. Don't put a soft one against a chocolate one. The one exception is the groups with only torrons vicens.
- Do say where a price comes from and when it was seen. Don't guess one.
- Do keep one burgundy button for each step. Don't use it for a filter.
