import os
HERE=os.path.dirname(os.path.abspath(__file__))
import json, re, collections, unicodedata, sys
exec(open(HERE+'/neardup.py').read().split('g=collections')[0])  # r (merged rows), n()
D=HERE+'/data/'
OBS='2026-12-09'
CANON={'producto-alcampo':'Producto Alcampo','el-corte-ingles':'El Corte Inglés','carrefour':'Carrefour',
       'eroski':'Eroski','flor-de-navidad':'Seasons Best','dulce-noel':'Dia Dulce Noel'}
def q(s): return "NULL" if s in (None,'') else "'"+str(s).replace("'","''")+"'"
rows=[]
drop=[]
for x in r:
    nm=x['product_name'].strip()
    if x['brand_id']=='nandu-jubany': drop.append(('vicens line, covered by vicens',nm)); continue
    if re.search(r'\bRilsan\b',nm,re.I): drop.append(('packaging variant',nm)); continue
    if x['brand_id']=='pico' and (nm.endswith('Hecho a Mano') and 'Cristal' not in nm and 'Negro con Almendras' not in nm or nm=='Torta Turrón de Alicante Alta Selección' or nm=='Turrón de Yema Tostada Sin Azúcar'):
        drop.append(('pico dup tier/lang',nm)); continue
    # packaging words are not part of the recipe name
    nm=re.sub(r'\s+(en|a)\s+(Estoig|Estuche)$','',nm)
    nm=re.sub(r'^Estuche de\s+','',nm)
    nm=re.sub(r'\s+(Caja|Estuche) de Madera\b','',nm)
    if x['brand_id']=='eroski': x['retailer']='Eroski'
    # peanut bars are not almond tou/dur: keep them out of like-for-like arenas
    if re.search(r'cacahuet|cacauet',nm,re.I) and x['type'] in ('tou','dur','guirlatxe','rovell-cremat'):
        x['type']='especialitat'
    if re.search(r'mini mix|^Tortas Mini',nm,re.I):
        drop.append(('assortment/mini pack',nm)); continue
    line=x['brand_name']; canon=CANON.get(x['brand_id'])
    if canon and line!=canon and line not in ('Dia Dulce Noel','Flor de Navidad'):
        nm=f"{nm} ({line})"
    if 'IGP Jijona' in nm and x['type']=='dur': nm=nm.replace('IGP Jijona','IGP Alicante'); x['igp']='alacant'
    x['name']=nm
    if any(y['brand_id']==x['brand_id'] and y['name']==nm for y in rows):
        drop.append(('dup after packaging strip',nm)); continue
    rows.append(x)
# --- existing seeded (000022) products: rename to their 2026 name
RENAME={('hacendado','Turrón blando'):'Turrón blando de almendras',('hacendado','Turrón duro'):'Turrón duro de almendras',
 ('favorina','Turrón blando'):'Turrón calidad suprema',('favorina','Turrón de chocolate con leche crujiente clásico'):'Turrón crujiente de chocolate con leche',
 ('carrefour-sensation','Turrón blando'):'Turrón blando sin gluten',('carrefour-sensation','Turrón duro'):'Turrón duro sin gluten',
 ('carrefour-sensation','Turrón de yema tostada'):'Turrón de yema tostada sin gluten',('carrefour-sensation','Turrón de chocolate con leche crujiente'):'Turrón crujiente de chocolate sin gluten',
 ('carrefour-sensation','Turrón de guirlache'):'Turrón de guirlache sin gluten',
 ('dulce-noel','Turrón de yema tostada suprema'):'Turrón yema tostada',('dulce-noel','Turrón de chocolate crujiente'):'Turrón crujiente clásico',
 ('producto-alcampo','Turrón de chocolate crujiente'):'Turrón de chocolate crujiente con arroz inflado',
 ('producto-alcampo','Turrón de Jijona Gourmet IGP'):'Turrón blando Indicación Geográfica Protegida Jijona (Producto Alcampo Collection)',
 ('producto-alcampo','Turrón de Alicante Gourmet IGP'):'Turrón duro Indicación Geográfica Protegida Alicante (Producto Alcampo Collection)',
 ('el-corte-ingles','Turrón blando'):'Turrón blando Sin Gluten Calidad Suprema',('el-corte-ingles','Turrón duro'):'Turrón duro Calidad Suprema',
 ('el-corte-ingles','Turrón de yema tostada'):'Turrón de yema tostada Calidad Suprema',('el-corte-ingles','Turrón de chocolate crujiente'):'Turrón de chocolate crujiente Calidad Suprema',
 ('el-corte-ingles','Turrón de guirlache'):'Turrón de guirlache Calidad Suprema',
 ('el-corte-ingles','Turrón de Jijona Selection'):'Turrón blando de Jijona Calidad Suprema IGP Jijona (El Corte Inglés Selection)',
 ('el-corte-ingles','Turrón duro de Alicante Selection'):'Turrón duro de Alicante Calidad Suprema IGP Alicante (El Corte Inglés Selection)',
 ('el-lobo','Turrón blando'):'Turrón de Jijona',('el-lobo','Turrón duro'):'Turrón de Alicante',
 ('1880','Turrón blando'):'Turrón de Jijona',('1880','Turrón duro'):'Turrón de Alicante',
 ('suchard','Turrón de chocolate crujiente clásico'):'turrón de chocolate crujiente clásico Calidad Suprema'}
seed=re.findall(r"\('([a-z0-9-]+)',\s*'((?:[^']|'')+)',\s*'([a-z-]+)',\s*(\d+),",open(HERE+'/../../migrations/000022_seed_brands_catalogue.up.sql').read())
seed=[(b,nm.replace("''","'"),t,g) for b,nm,t,g in seed if t not in ('maker','own_brand')]
byname={(x['brand_id'],x['name']):x for x in rows}
existing=[]  # (brand, oldname, x)
for b,nm,t,g in seed:
    new=RENAME.get((b,nm),nm)
    x=byname.get((b,new))
    if x: existing.append((b,nm,x)); x['existing']=True
    else: print('-- seed kept as is (no 2026 source):',b,nm,file=sys.stderr)
# --- vicens
vic=[]; vdisc=[]; sec='main'
for line in open(D+'vicens.psv',encoding='utf-8'):
    line=line.rstrip('\n')
    if line.startswith('UNCONFIRMED'): sec='unc'; continue
    if line.startswith('IN_DB_NOT_ON_SALE'): sec='disc'; continue
    if sec=='disc' and line.strip(): vdisc.append(line.strip()); continue
    if sec!='main' or line.startswith('brand_id') or not line.strip(): continue
    p=line.split('|'); vic.append((p[4],p[12]))
vmatch={}
for x in rows:
    if x['brand_id']=='vicens':
        m=dict(vic).get(x['product_name'])
        if m and m!='NEW': x['existing']=True; x['dbname']=m
def adria(s): return s.replace('- Albert Adrià','- Adrià Natura')
out=[]
w=out.append
w("""-- Catalogue wave 2: every turrón on sale for Christmas 2026 (Torrorèndum 2.0).
--
-- Generated by tools/catalogue/build.py from the research tables in
-- tools/catalogue/data/*.psv (one row per product, each with the shop or brand
-- page it was read from on 2026-12-09, or a Sept-Dec 2026 article).
--
-- What it does, without touching any existing Id, vote, pairing or rating:
-- 1. New brands (supermarket own-brands, makers, artisans).
-- 2. One brand arena per product type with products from 2+ brands.
-- 3. Existing products: renamed to their 2026 pack name where the 2025 seed
--    used a generic one, weight set, and a dated 2026 price added.
-- 4. Vicens products no longer on vicens.com are marked Discontinued (kept
--    with their history, hidden from duels and rankings).
-- 5. New products (image generic.svg) with a dated 2026 price when known.
-- Re-running is a no-op.
""")
# brands
known={'vicens','hacendado','favorina','carrefour-sensation','dulce-noel','flor-de-navidad','producto-alcampo','el-corte-ingles','antiu-xixona','el-lobo','el-almendro','1880','delaviuda','suchard'}
nb={}
for x in rows:
    if x['brand_id'] not in known and x['brand_id'] not in nb:
        nm=CANON.get(x['brand_id'],x['brand_name'])
        if x['brand_id']=='ametller-origen': nm='Ametller Origen'
        nb[x['brand_id']]=(nm,x['kind'],x['retailer'] if x['kind']=='own_brand' else '')
w('INSERT INTO "Brands" ("Id", "Name", "Kind", "Retailer") VALUES')
w(',\n'.join(f"    ({q(k)}, {q(v[0])}, {q(v[1])}, {q(v[2])})" for k,v in sorted(nb.items()))+'\nON CONFLICT ("Id") DO NOTHING;\n')
w("""UPDATE "Brands" SET "Name" = 'Seasons Best', "Description" = 'Marca de torrons d''Aldi des del 2026 (abans Flor de Navidad).'
 WHERE "Id" = 'flor-de-navidad' AND "Name" = 'Flor de Navidad';
UPDATE "Brands" SET "Name" = 'Dia Dulce Noel' WHERE "Id" = 'dulce-noel' AND "Name" = 'Dulce Noel';
""")
# arenas
tb=collections.defaultdict(set)
for x in rows: tb[x['type']].add(x['brand_id'])
tb['tou'].add('vicens')
ARENA={'agramunt':("Duel de marques: Agramunt","El torró d''Agramunt de cada marca, cara a cara."),
 'nata-nous':("Duel de marques: nata i nous","La nata amb nous de cada marca, cara a cara."),
 'coco':("Duel de marques: coco","El torró de coco de cada marca, cara a cara."),
 'festuc':("Duel de marques: festuc","El torró de festuc de cada marca, cara a cara."),
 'xocolata-fruits-secs':("Duel de marques: xocolata amb fruits secs","Xocolata amb ametlles o avellanes de cada marca, cara a cara."),
 'trufa':("Duel de marques: trufa","El torró de trufa de cada marca, cara a cara."),
 'praline':("Duel de marques: praliné","El praliné de cada marca, cara a cara."),
 'massapa':("Duel de marques: massapà","El massapà de cada marca, cara a cara."),
 'fruita':("Duel de marques: fruites","El torró de fruites de cada marca, cara a cara."),
 'especialitat':("Duel de marques: sabors d''autor","Sabors creatius de cada marca, cara a cara.")}
w('INSERT INTO "Classes" ("Id", "Name", "Description", "ProductType") VALUES')
w(',\n'.join(f"    ('arena-{t}', '{a}', '{b}', '{t}')" for t,(a,b) in ARENA.items() if len(tb[t])>=2)+'\nON CONFLICT ("Id") DO NOTHING;\n')
arena_types={'tou','dur','rovell-cremat','xocolata-crocant','guirlatxe'}|{t for t in ARENA if len(tb[t])>=2}
def cents(x):
    return int(round(float(x['price_eur'])*100)) if x['price_eur'] else None
def grams(x): return int(float(x['weight_g'])) if x['weight_g'] else None
# existing seeded renames
w('-- 3. 2025-seeded products: 2026 pack names and weights.')
for b,old,x in existing:
    sets=[]
    if x['name']!=old: sets.append(f'"Name" = {q(x["name"])}')
    if grams(x): sets.append(f'"WeightGrams" = {grams(x)}')
    if x['igp']: sets.append(f'"Igp" = {q(x["igp"])}')
    if sets: w(f'UPDATE "Torrons" SET {", ".join(sets)} WHERE "Brand" = {q(b)} AND "Name" = {q(old)};')
w('')
for x in rows:
    if x['brand_id']=='vicens' and x.get('existing') and grams(x):
        w(f'UPDATE "Torrons" SET "WeightGrams" = {grams(x)} WHERE "Brand" = \'vicens\' AND "Name" = {q(adria(x["dbname"]))} AND "WeightGrams" IS NULL;')
w('\n-- 4. Vicens products no longer sold (checked against the full vicens.com catalogue).')
w('UPDATE "Torrons" SET "Discontinued" = true WHERE "Brand" = \'vicens\' AND "Name" IN (\n    '+',\n    '.join(q(adria(s)) for s in vdisc)+');\n')
# new products
def klass(x):
    t=x['type']
    if x['brand_id']!='vicens': return 'arena-'+t if t in arena_types else 'arena-especialitat'
    if re.search(r'Adri',x['product_name']): return '4'
    if t in ('xocolata-crocant','xocolata-fruits-secs','trufa','praline'): return '3'
    if t=='especialitat': return '2'
    return '1'
new=[x for x in rows if not x.get('existing')]
w('CREATE TEMP TABLE seed_2026 (brand TEXT, name TEXT, type TEXT, class TEXT, grams INT, igp TEXT, price_cents INT, retailer TEXT, source TEXT) ON COMMIT DROP;')
w('INSERT INTO seed_2026 VALUES')
vals=[]
for x in new:
    vals.append(f"    ({q(x['brand_id'])}, {q(x['name'])}, {q(x['type'])}, {q(klass(x))}, {grams(x) or 'NULL'}, {q(x['igp'])}, {cents(x) or 'NULL'}, {q(x['price_retailer'] or x['retailer'] or x['brand_name'])}, {q(x['source_url'][:500])})")
w(',\n'.join(vals)+';\n')
w('''INSERT INTO "Torrons" ("Id", "Name", "Image", "Class", "Brand", "Type", "WeightGrams", "Igp", "SourceUrl", "YearAdded")
SELECT gen_random_uuid(), s.name, 'generic.svg', s.class, s.brand, s.type, s.grams, s.igp, s.source, 2026
FROM seed_2026 s
WHERE NOT EXISTS (SELECT 1 FROM "Torrons" t WHERE t."Brand" = s.brand AND t."Name" = s.name);
''')
# prices for all (existing + new)
w('-- 5. Prices seen on 2026-12-09 (existing and new products).')
w('CREATE TEMP TABLE price_2026 (brand TEXT, name TEXT, price_cents INT, grams INT, retailer TEXT, source TEXT) ON COMMIT DROP;')
pv=[]
for x in rows:
    c,g=cents(x),grams(x)
    if not (c and g): continue
    nm=adria(x['dbname']) if x['brand_id']=='vicens' and x.get('existing') else x['name']
    pv.append(f"    ({q(x['brand_id'])}, {q(nm)}, {c}, {g}, {q(x['price_retailer'] or x['retailer'] or x['brand_name'])}, {q(x['source_url'][:500])})")
w('INSERT INTO price_2026 VALUES\n'+',\n'.join(pv)+';\n')
w(f'''INSERT INTO "ProductPrices" ("Id", "Torro", "Retailer", "PriceCents", "WeightGrams", "ObservedAt", "SourceUrl")
SELECT gen_random_uuid(), t."Id", p.retailer, p.price_cents, p.grams, DATE '{OBS}', p.source
FROM price_2026 p
JOIN "Torrons" t ON t."Brand" = p.brand AND t."Name" = p.name
WHERE NOT EXISTS (SELECT 1 FROM "ProductPrices" x WHERE x."Torro" = t."Id" AND x."ObservedAt" = DATE '{OBS}');''')
open(HERE+'/../../migrations/000023_catalogue_2026.up.sql','w').write('\n'.join(out)+'\n')
print('rows',len(rows),'new',len(new),'existing',sum(1 for x in rows if x.get('existing')),'prices',len(pv),'new brands',len(nb),'arenas',sorted(arena_types),'vdisc',len(vdisc),file=sys.stderr)
print('dropped',len(drop),file=sys.stderr)
print({t:len(b) for t,b in tb.items()},file=sys.stderr)
