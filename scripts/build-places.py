"""Build the local place directory from GeoNames cities15000.zip, admin1CodesASCII.txt
and countryInfo.txt. Pass the directory containing the three files as argument 1.
Source https://download.geonames.org/export/dump/ under CC BY 4.0.
"""
import gzip
import json
import sys
from pathlib import Path
from zipfile import ZipFile

src = Path(sys.argv[1])
def table(filename, column):
    rows = (src / filename).read_text().splitlines()
    return {row[0]: row[column] for line in rows if line and not line.startswith('#')
            for row in [line.split('\t')]}

countries = table('countryInfo.txt', 4)
regions = table('admin1CodesASCII.txt', 1)
places = {country: [] for country in countries.values()}
for key, region in regions.items():
    if key[:2] in countries:
        places[region + ', ' + countries[key[:2]]] = []

with ZipFile(src / 'cities15000.zip') as z:
    rows = [line.decode().split('\t') for line in z.open('cities15000.txt')]
for row in sorted(rows, key=lambda r: -int(r[14])):
    if row[7] not in {'PPL', 'PPLA', 'PPLA2', 'PPLA3', 'PPLA4', 'PPLA5', 'PPLC'} or row[8] not in countries:
        continue
    region = regions.get(row[8] + '.' + row[10])
    label = ', '.join(filter(None, [row[1], region, countries[row[8]]]))
    # Some former municipalities are still classified as populated places.
    if label in {'Etobicoke, Ontario, Canada', 'North York, Ontario, Canada',
                 'Scarborough, Ontario, Canada', 'York, Ontario, Canada', 'East York, Ontario, Canada'}:
        continue
    # A shared city centre, never a device position. Prefer the largest namesake.
    places.setdefault(label, [round(float(row[4]), 3), round(float(row[5]), 3)])
data = {k: v for k, v in places.items() if len(k) <= 120}
dest = Path(__file__).resolve().parents[1] / 'apps/api/internal/profile/places.json.gz'
dest.write_bytes(gzip.compress(json.dumps(data, ensure_ascii=False, separators=(',', ':')).encode(), mtime=0))
print(len(data), 'places')
