"""Download product photos for catalogue items that still use generic.svg.

Needs Pillow and open network access (cloud sessions are blocked from the shops).

  python3 tools/catalogue/photos.py fetch [--target 300]   resumable; stops at the target
  python3 tools/catalogue/photos.py sheets                 contact sheets for the visual check
  python3 tools/catalogue/photos.py reject FILE [FILE...]  drop photos that failed that check
  python3 tools/catalogue/photos.py migration NNNNNN       write migrations/NNNNNN_product_photos.* for the photos no migration shows yet

Pages come from data/photo-pages.psv, most widely sold brands first. Results, with
the page and image each photo came from, go to data/photos.psv. robots.txt is
respected, and each site gets at most one request every two seconds.
"""
import argparse, hashlib, html, io, json, os, re, sys, time, unicodedata
import urllib.error, urllib.parse, urllib.request, urllib.robotparser
from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.normpath(os.path.join(HERE, '..', '..'))
PAGES = os.path.join(HERE, 'data', 'photo-pages.psv')
RESULTS = os.path.join(HERE, 'data', 'photos.psv')
SUBDIR = 'cataleg'
OUT = os.path.join(ROOT, 'public', 'images', SUBDIR)
SHEETS = os.environ.get('SHEETS_DIR', '/tmp/torrons-photo-sheets')
FIELDS = ['brand_id', 'product_name', 'status', 'file', 'image_url', 'page_url', 'sha']
UA = 'Mozilla/5.0 (compatible; catalogue-photos/1.0)'
DELAY = float(os.environ.get('PHOTO_DELAY', '2'))
MIN_SIDE, SIZE, QUALITY = 250, 600, 82
NOT_A_PRODUCT = re.compile(r'logo|placeholder|no[-_]?image|sin[-_]?imagen|favicon|/og\.png|\.svg(\?|$)', re.I)

last_hit, robots = {}, {}


def get(url, accept='*/*'):
    parts = urllib.parse.urlsplit(url)
    url = urllib.parse.urlunsplit((parts.scheme, parts.netloc, urllib.parse.quote(parts.path, safe="/%:@!$&'()*+,;=~"),
                                   urllib.parse.quote(parts.query, safe="/%:@!$&'()*+,;=?~"), ''))
    host = parts.netloc
    if host not in robots:
        rp = urllib.robotparser.RobotFileParser(f'{parts.scheme}://{host}/robots.txt')
        try:
            with urllib.request.urlopen(urllib.request.Request(rp.url, headers={'User-Agent': UA}), timeout=20) as r:
                rp.parse(r.read().decode('utf-8', 'replace').splitlines())
        except urllib.error.HTTPError as e:
            rp.disallow_all, rp.allow_all = e.code in (401, 403), e.code not in (401, 403)
        except (OSError, ValueError):
            rp.disallow_all = True
        robots[host] = rp
    if not robots[host].can_fetch(UA, url):
        raise PermissionError('robots')
    wait = last_hit.get(host, 0) + DELAY - time.time()
    if wait > 0:
        time.sleep(wait)
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers={'User-Agent': UA, 'Accept': accept}), timeout=30) as r:
            if r.headers.get('x-amzn-waf-action'):  # a bot check, sent as an empty 202
                raise PermissionError('bot challenge')
            return r.read(15_000_000)
    finally:
        last_hit[host] = time.time()


def products(node):
    """Every schema.org Product in a JSON-LD tree."""
    if isinstance(node, list):
        for x in node:
            yield from products(x)
    elif isinstance(node, dict):
        kind = node.get('@type')
        if kind == 'Product' or (isinstance(kind, list) and 'Product' in kind):
            yield node
        yield from products(node.get('@graph', []))
        yield from products(node.get('mainEntity', []))


def candidates(page, base):
    found = []
    for block in re.findall(r'<script[^>]*application/ld\+json[^>]*>(.*?)</script>', page, re.S | re.I):
        try:
            data = json.loads(block)
        except ValueError:
            continue
        for p in products(data):
            img = p.get('image')
            img = img[0] if isinstance(img, list) and img else img
            img = (img.get('url') or img.get('contentUrl')) if isinstance(img, dict) else img
            if isinstance(img, str):
                found.append(img)
    for tag in re.findall(r'<meta[^>]+>', page, re.I):
        if re.search(r'(property|name)\s*=\s*["\']og:image(:secure_url)?["\']', tag, re.I):
            m = re.search(r'content\s*=\s*"([^"]*)"|content\s*=\s*\'([^\']*)\'', tag, re.I)
            if m:
                found.append(html.unescape(m.group(1) or m.group(2) or ''))
    # Eroski, Familia and Caprabo share a shop with no metadata: the main shot is the zoom link
    found += re.findall(r'href="([^"]+)" class="product-detail-main zoomable"', page)
    found += re.findall(r'<img id="bigpic"[^>]*\ssrc="([^"]+)"', page)  # PrestaShop's main shot
    # WooCommerce's gallery links its first shot to the full-size file
    found += re.findall(r'<a href="([^"]+)">\s*<img[^>]*class="wp-post-image"', page)[:1]
    if 'antiuxixona.com' in base:  # no metadata there: the product shot lives under its own folder
        found += re.findall(r'(?:src|href)="([^"]*/images/productos/(?:antiuxixona|la_fama)/[^"]+)"', page)
    out = []
    for u in found:
        if not u or NOT_A_PRODUCT.search(u):
            continue
        u = urllib.parse.urljoin(base, u)
        if '/images-v3/' in u:
            u = re.sub(r'/\d+x\d+\.jpg', '/500x500.jpg', u)
        if 'vicens.com/cdnassets/' in u:
            u = re.sub(r'_[ms]\.jpg$', '_l.jpg', u)
        if u not in out:
            out.append(u)
    return out


def slug(s):
    s = unicodedata.normalize('NFKD', s.lower())
    return re.sub(r'[^a-z0-9]+', '-', ''.join(c for c in s if not unicodedata.combining(c))).strip('-')


def file_name(brand, product):
    """At most 36 characters with the folder: "Torrons"."Image" is VARCHAR(36)."""
    tag = hashlib.sha256((brand + product).encode()).hexdigest()[:6]
    return f"{slug(product)[:17].strip('-')}-{tag}.jpg"


def to_jpeg(raw):
    im = Image.open(io.BytesIO(raw), formats=('JPEG', 'PNG', 'WEBP'))  # never EPS: Pillow runs Ghostscript on it
    im.load()
    if min(im.size) < MIN_SIDE:
        raise ValueError(f'too small {im.size[0]}x{im.size[1]}')
    if max(im.size) > 3 * min(im.size):
        raise ValueError('banner shape')
    im = im.convert('RGBA')
    flat = Image.new('RGB', im.size, 'white')
    flat.paste(im, mask=im.getchannel('A'))
    flat.thumbnail((SIZE, SIZE), Image.LANCZOS)
    buf = io.BytesIO()
    flat.save(buf, 'JPEG', quality=QUALITY, optimize=True, progressive=True)
    return buf.getvalue()


def read(path):
    if not os.path.exists(path):
        return []
    with open(path, encoding='utf-8') as f:
        lines = [l.rstrip('\n').split('|') for l in f if l.strip()]
    return [dict(zip(lines[0], l)) for l in lines[1:]]


def save(rows):
    with open(RESULTS, 'w', encoding='utf-8') as f:
        f.write('|'.join(FIELDS) + '\n')
        for r in rows:
            f.write('|'.join(str(r.get(k, '')).replace('|', '%7C').replace('\n', ' ') for k in FIELDS) + '\n')


def drop(row, status):
    path = os.path.join(ROOT, 'public', 'images', row['file'])
    if row['file'] and os.path.exists(path):
        os.remove(path)
    row['status'], row['file'] = status, ''


def fetch(target):
    os.makedirs(OUT, exist_ok=True)
    rows = read(RESULTS)
    done = {(r['brand_id'], r['product_name']) for r in rows}
    for p in read(PAGES):
        if sum(r['status'] == 'ok' for r in rows) >= target:
            break
        if (p['brand_id'], p['product_name']) in done:
            continue
        row = dict(p, status='no image on page', file='', image_url='', sha='')
        try:
            page = get(p['page_url'], 'text/html').decode('utf-8', 'replace')
            for url in candidates(page, p['page_url']):
                row['image_url'] = url
                try:
                    raw = get(url, 'image/jpeg,image/png,image/webp,*/*;q=0.5')
                    jpg = to_jpeg(raw)
                except (OSError, ValueError) as e:
                    row['status'] = f'image: {e}'
                    continue
                row['sha'] = hashlib.sha256(jpg).hexdigest()[:16]
                twins = [r for r in rows if r['sha'] == row['sha']]
                if twins:  # one picture for several products proves nothing about any of them
                    for t in twins:
                        drop(t, 'shared image')
                    row['status'] = 'shared image'
                    break
                name = file_name(p['brand_id'], p['product_name'])
                with open(os.path.join(OUT, name), 'wb') as f:
                    f.write(jpg)
                row['status'], row['file'] = 'ok', f'{SUBDIR}/{name}'
                break
        except (OSError, ValueError) as e:
            row['status'] = f'page: {e}'
        rows.append(row)
        save(rows)
        print(f"{sum(r['status'] == 'ok' for r in rows):4} ok | {row['status']} | {p['brand_id']} | {p['product_name']}", flush=True)
    summary(rows)


def summary(rows):
    count = {}
    for r in rows:
        kind = 'ok' if r['status'] == 'ok' else r['status']
        key = (urllib.parse.urlsplit(r['page_url']).netloc, kind)
        count[key] = count.get(key, 0) + 1
    print('\nsite | result | products')
    for (host, kind), n in sorted(count.items()):
        print(f'{host} | {kind} | {n}')


def sheets():
    os.makedirs(SHEETS, exist_ok=True)
    ok = [r for r in read(RESULTS) if r['status'] == 'ok']
    for i in range(0, len(ok), 20):
        sheet = Image.new('RGB', (1250, 1160), 'white')
        d = ImageDraw.Draw(sheet)
        for j, r in enumerate(ok[i:i + 20]):
            x, y = (j % 5) * 250, (j // 5) * 290
            im = Image.open(os.path.join(ROOT, 'public', 'images', r['file']))
            im.thumbnail((240, 230))
            sheet.paste(im, (x + 5, y + 5))
            label = f"{i + j + 1}. {r['brand_id']}: {r['product_name']}"
            for k in range(0, min(len(label), 114), 38):
                d.text((x + 5, y + 238 + k // 38 * 14), label[k:k + 38], fill='black')
        path = os.path.join(SHEETS, f'sheet-{i // 20 + 1:02}.jpg')
        sheet.save(path, quality=85)
        print(path)
    for i, r in enumerate(ok):
        print(i + 1, r['file'])


def sql(s):
    return "'" + s.replace("'", "''") + "'"


def migrated(skip=''):
    """The text of every migration but skip, to look up photos already set."""
    folder, text = os.path.join(ROOT, 'migrations'), ''
    for name in sorted(os.listdir(folder)):
        if name.endswith('.up.sql') and name != skip:
            with open(os.path.join(folder, name), encoding='utf-8') as f:
                text += f.read()
    return text


def reject(files):
    rows, set_already = read(RESULTS), migrated()
    for f in files:
        if sql(f) in set_already:
            # Deleting the file would leave its product pointing at nothing.
            sys.exit(f'a migration already shows {f}: write one that resets its product to generic.svg')
        hit = [r for r in rows if r['file'] == f]
        if not hit:
            sys.exit(f'not in photos.psv: {f}')
        drop(hit[0], 'rejected: wrong product')
    save(rows)


def migration(number):
    if not re.fullmatch(r'\d{6}', number):
        sys.exit('the migration number has six digits')
    own = f'{number}_product_photos.up.sql'
    taken = max(n[:6] for n in os.listdir(os.path.join(ROOT, 'migrations')) if not n.startswith(own[:-6]))
    if number <= taken:
        sys.exit(f'{taken} exists already: use a higher number')
    # Photos an earlier migration already set stay out, so that undoing this
    # one leaves them in place.
    earlier = migrated(skip=own)
    ok = [r for r in read(RESULTS) if r['status'] == 'ok' and sql(r['file']) not in earlier]
    if not ok:
        sys.exit('no photo is new since the earlier migrations')
    values = ',\n'.join(f"    ({sql(r['brand_id'])}, {sql(r['product_name'])}, {sql(r['file'])})" for r in ok)
    base = os.path.join(ROOT, 'migrations', f'{number}_product_photos')
    with open(base + '.up.sql', 'w', encoding='utf-8') as f:
        f.write(f'''-- Product photos for {len(ok)} catalogue items that used generic.svg.
-- Generated by tools/catalogue/photos.py; each photo's page and image address are
-- in tools/catalogue/data/photos.psv. Only "Image" changes. Re-running is a no-op.
UPDATE "Torrons" t SET "Image" = p.image
FROM (VALUES
{values}
) AS p (brand, name, image)
WHERE t."Brand" = p.brand AND t."Name" = p.name AND t."Image" = 'generic.svg';
''')
    files = ',\n'.join(f"    {sql(r['file'])}" for r in ok)
    with open(base + '.down.sql', 'w', encoding='utf-8') as f:
        f.write(f'''-- Only the photos this migration set; earlier ones stay.
UPDATE "Torrons" SET "Image" = 'generic.svg' WHERE "Image" IN (
{files}
);
''')
    print(base + '.up.sql', len(ok))


if __name__ == '__main__':
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest='cmd', required=True)
    sub.add_parser('fetch').add_argument('--target', type=int, default=300)
    sub.add_parser('sheets')
    sub.add_parser('reject').add_argument('files', nargs='+')
    sub.add_parser('migration').add_argument('number')
    a = ap.parse_args()
    {'fetch': lambda: fetch(a.target), 'sheets': sheets,
     'reject': lambda: reject(a.files), 'migration': lambda: migration(a.number)}[a.cmd]()
