import sys, re, unicodedata, csv, json
import os
ROOT=os.path.dirname(os.path.abspath(__file__))
D=ROOT+'/data/'
TYPES=set("tou dur agramunt guirlatxe rovell-cremat nata-nous coco festuc xocolata-crocant xocolata-fruits-secs trufa praline massapa fruita especialitat".split())
def norm(s):
    s=unicodedata.normalize('NFKD',s.lower()); s=''.join(c for c in s if not unicodedata.combining(c))
    return re.sub(r'[^a-z0-9]+',' ',s).strip()
rows={}; problems=[]; order=['vicens','makers','discount','hyper','catalan']
for f in order:
    hdr=None
    for i,line in enumerate(open(D+f+'.psv',encoding='utf-8')):
        line=line.rstrip('\n')
        if not line.strip(): continue
        if re.match(r'#?\s*(UNCONFIRMED|IN_DB_NOT)',line): break
        if line.startswith('#'): continue
        p=line.split('|')
        if hdr is None: hdr=p; continue
        if len(p)<12: problems.append((f,i+1,'cols',line[:80])); continue
        r=dict(zip(hdr,p)); r['file']=f
        if r['type'] not in TYPES: problems.append((f,i+1,'type',r['type'])); continue
        for k in ('weight_g','price_eur'):
            v=r[k].strip().replace(',','.')
            if v and not re.fullmatch(r'\d+(\.\d+)?',v): problems.append((f,i+1,k,v)); v=''
            r[k]=v
        if r['igp'] not in ('','xixona','alacant','agramunt'): problems.append((f,i+1,'igp',r['igp'])); r['igp']=''
        key=(r['brand_id'],norm(r['product_name']))
        if key in rows:
            problems.append((f,i+1,'dup-of-'+rows[key]['file'],r['product_name'])); continue
        rows[key]=r
json.dump(list(rows.values()),open(ROOT+'/merged.json','w'),ensure_ascii=False,indent=0)
print(len(rows),'rows'); [print(*p) for p in problems]
