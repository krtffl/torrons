import os
import json,re,unicodedata,collections,itertools
r=json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)),'merged.json')))
T=[('torro','turron'),('xocolata','chocolate'),('ametlles','almendras'),('ametlla','almendra'),('sense sucres afegits','sin azucar'),('sense sucre afegit','sin azucar'),('sin azucares anadidos','sin azucar'),('crema cremada','yema tostada'),('gema cremada','yema tostada'),('alacant','alicante'),('xixona','jijona'),('cruixent','crujiente'),('amb llet','con leche'),('amb','con'),('festuc','pistacho'),('avellana','avellana'),('negre','negro'),('blanca','blanco'),(' de ',' '),(' d ',' '),(' i ',' y '),('calidad suprema',''),('hecho a mano',''),('envase rilsan',''),('alta seleccion',''),('artesa','')]
def n(s):
    s=unicodedata.normalize('NFKD',s.lower()); s=''.join(c for c in s if not unicodedata.combining(c))
    s=' '+re.sub(r'[^a-z0-9]+',' ',s)+' '
    for a,b in T: s=s.replace(' '+a+' ',' '+b+' ') if ' ' in a else re.sub(r'\b'+a+r'\b',b,s)
    return ' '.join(w for w in s.split() if w not in ('de','del','la','el','con','y','turron'))
g=collections.defaultdict(list)
for x in r: g[(x['brand_id'],x['type'],n(x['product_name']))].append(x)
for k,v in g.items():
    if len(v)>1: print(k[0],'|',' || '.join(f"{y['product_name']} [{y['file']} {y['weight_g']}g]" for y in v))
