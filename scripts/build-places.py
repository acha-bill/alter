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
# First-level divisions in these city-states and territories are districts.
city_states = {'HK', 'MO', 'SG', 'MC', 'VA'}
places = {country: [] for country in countries.values()}
for key, region in regions.items():
    if key[:2] in countries and key[:2] not in city_states:
        places[region + ', ' + countries[key[:2]]] = []

# GeoNames also marks some district seats as ordinary populated places.
# Collapse records within municipal boundaries. Never merge by proximity,
# which would turn neighbouring independent cities into the same city.
city_regions = {
    'AR.07': 'Buenos Aires', 'CN.22': 'Beijing', 'CN.23': 'Shanghai',
    'CO.34': 'Bogotá', 'KR.11': 'Seoul', 'MX.09': 'Mexico City',
    'TR.34': 'Istanbul', 'US.DC': 'Washington',
}


def municipality(row):
    country, state, county, third, fourth = row[8], *row[10:14]
    region = country + '.' + state
    if country in city_states:
        return row[7] == 'PPLC'
    if region in city_regions:
        return row[1] == city_regions[region]
    if region == 'US.NY' and county in {'005', '047', '061', '081', '085'}:
        return row[1] == 'New York City'
    if region == 'GB.ENG' and county == 'GLA':
        return row[1] == 'London'
    if region == 'CA.08' and county == '3520':
        return row[1] == 'Toronto'
    if region == 'CA.10' and third == '66023':
        return row[1] == 'Montréal'
    if country == 'FR' and fourth in {'75056', '13055', '69123'}:
        return row[1] in {'Paris', 'Marseille', 'Lyon'}
    if region == 'IN.07':
        return row[1] in {'New Delhi', 'Delhi'}
    return True


with ZipFile(src / 'cities15000.zip') as z:
    rows = [line.decode().split('\t') for line in z.open('cities15000.txt')]
for row in sorted(rows, key=lambda r: -int(r[14])):
    if row[7] not in {'PPL', 'PPLA', 'PPLA2', 'PPLA3', 'PPLA4', 'PPLA5', 'PPLC'} or row[8] not in countries:
        continue
    if not municipality(row):
        continue
    region = None if row[8] in city_states else regions.get(row[8] + '.' + row[10])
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
