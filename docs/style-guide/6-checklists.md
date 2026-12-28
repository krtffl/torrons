# Checklists

## Adding a page

1. Is the question it answers already answered? Look at «Every page». One question, one page.
2. Get dídac's yes on the page and on its text.
3. Make the file in `public/templates`. The example below is the smallest correct page.
4. Add a function for it in `internal/http/content_handler.go`.
5. Add its address in `internal/http/server.go`, beside `/sobre`.
6. If search engines may show it, add it to `staticPages` in `internal/http/seo_handler.go`. If not, add `<meta name="robots" content="noindex, follow">` to the page.
7. Add a link to it. The footer is in `partials.html`. Add the start of its address to `data-nav` if it belongs to a place in the menu.
8. Add its row in «Every page».
9. Look at it at 320, 390, 768 and 1440px. Use it with the keyboard only.
10. Run the checks.

```html
{{ if not .HX }}
<!DOCTYPE html>
<html lang="ca">
  <head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <meta name="description" content="com guardar el torró obert.">
    <link rel="canonical" href="https://torro.cat/conservar-torro">
    <meta property="og:title" content="com es conserva el torró">
    <meta property="og:image" content="https://torro.cat/public/assets/og/site.png?v=3">
    {{ template "head-assets" }}
    <title>com es conserva el torró - torrorèndum</title>
  </head>
  <body>
    {{ template "header" . }}
    <main id="main-content" tabindex="-1">{{ template "conservar" . }}</main>
    {{ template "footer" . }}
  </body>
</html>
{{ else }}{{ template "conservar" . }}{{ end }}

{{ define "conservar" }}
<div class="wrap page">
    <h1 class="display display--l">Com es conserva el torró</h1>
    <p class="lead">Una línia que diu què hi ha aquí.</p>
    <div class="prose"><p>El text de la pàgina.</p></div>
    <a class="button" href="/vota">Vota</a>
</div>
{{ end }}
```

```go
func (h *Handler) conservar(w http.ResponseWriter, r *http.Request) {
	h.renderStaticPage(w, "conservar.html", isHX(r))
}
```

```go
r.Get("/conservar-torro", srv.handler.conservar)
```

For a long page to read, copy `igp.html`. It has the side column and the text for search engines.

## Adding a feature

1. Look in «What already exists»: is it there, or was it turned down?
2. Write in two lines who needs it and how you will know it works. Get dídac's yes.
3. Does it change who wins? That is a separate yes, and it waits until the vote is closed.
4. Does it need an outside service, an account or money? Another separate yes.
5. Decide what the reader sees in every case: at first, nothing found, failed, no scripts, too few votes.
6. A figure from votes says how many duels it has. Under 20 it says «provisional».
7. Does it keep something new? Change the answer in `about.html`, in both places, and the lists in «What already exists».
8. A change in the database is two new files in `migrations`: one to do it and one to undo it. Never edit one that has been released.
9. Something that saves needs a limit for each person, like the votes in `server.go`.
10. Scripts go in `public/js/site.js`. There is no React or similar.
11. Everything you press is 44px or more.
12. Add a test beside the code, in `internal/http`.
13. Add its row in «What already exists», and its pieces in «Every piece». Run the checks.

## Changing a colour, a size or a space

1. Get dídac's yes.
2. Colours, corners and times are at the top of `public/css/main.css`. The main burgundy is `--color-competition`. `--color-focus` has the same value: change both.
3. If it is the burgundy, change it too in `theme-color` in `partials.html`, in `public/icons/site.webmanifest`, in the mark and every icon, in `embed_leaderboard.html`, and in the cards to share: `tools/og/render.js` and `internal/sharecard`.
4. If it is the brown text, change it too inside `--chevron` in `site.css`. That is the arrow of the list of types.
5. Sizes are in the rules of `site.css`. `guide.json` says which rule has each one.
6. In `partials.html`, change the word after `?v=` in the lines of the styles. Otherwise readers keep the old ones.
7. Change `tokens.json` and `guide.json`, in `docs/style-guide/`. The check says which.
8. If it is a colour, measure the contrast again and correct the table in this guide.
9. Look at the home, a ranking and a torró, on a phone and on a computer.

## Adding a torró

1. Find it in the shop of its maker or of a supermarket. Never guess a name, a weight or a price.
2. Check that it is not here already with another name. Two sizes of the same recipe are one torró. `tools/catalogue/data/SPEC.md` has every rule, with the list of types.
3. Add its line to the right file in `tools/catalogue/data`, with the page where you saw it.
4. Make a new migration with `make migrate-create`. Copy the shape of `000022_…`: brand if it is new, torró, and price with its date and source. In the undo file, take out only what you added.
5. Leave the photo as `generic.svg`. The page then shows the drawing. Photos wait for dídac's answer on their rights.
6. Run the site. Its duels are made when it starts.
7. Look for it in `/cerca`, open its page, and see its type in `/tipus/…`. It says «provisional».

A new type also needs its names and its three colours in `internal/http/torro_type.go`, its group in the database, and dídac's yes.

To take one out, mark it as `Discontinued`. Never delete it, or its votes go too.

## Starting a new year's vote

Do it after 31 January and before 1 November. If you add the new year sooner, the winners leave the home.

1. Get dídac's answer: does the new vote start from zero? Today it does not. The code counts every vote ever made.
2. Add the year to `editions` in `internal/http/edition_handler.go`: the year, the moment it closes and its two addresses. Leave the old year there. Its page stays as it was.
3. Make its two pictures to share with `tools/og/render.js`. A test fails without them. The other pictures say «nadal 2026» too.
4. Change the links that are written by hand: two in the footer and two in `content-rail`, all in `partials.html`.
5. Change the tests that say 2026 in `home_handler_test.go`.
6. Bring prices and torrons up to date.
7. For the new game, add its row to `Seasons` with a migration. `docs/GAME.md` says how.
8. For today's duel, add a campaign to the database.

The countdown, the closing, the winners, the site map and the filters follow by themselves.

## Done means

The list in [Shared site rules](https://claude.ai/artifact/9NaxVSYJJ3Xr5zEiYyuXjH), and here also: the checks pass, no ranking looks surer than it is, and this guide says what the site now does.
