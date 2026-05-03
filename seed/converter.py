import csv
from datetime import datetime
import random

def convert_csv_format(input_file, output_file):    
    with open(input_file, 'r', encoding='utf-8') as infile, \
         open(output_file, 'w', encoding='utf-8', newline='') as outfile:
        
        fieldnames = [
            'listing_id', 'valuation_type', 'source_name', 'source_url',
            'property_type', 'commercial_subtype', 'address', 'district',
            'latitude', 'longitude', 'area_total', 'rooms', 'floor',
            'floors_total', 'condition', 'listing_price', 'observed_at'
        ]
        writer = csv.DictWriter(outfile, fieldnames=fieldnames)
        writer.writeheader()
        
        reader = csv.DictReader(infile)
        lis_id = 0
        for row in reader:
            if row.get("region") != "2661":
                continue
            lis_id += 1

            listing_id = f"res_{lis_id:05d}"
            valuation_type = 'residential'
            source_name = random.choice(["avito", "cian"])
            source_url = ""
            property_type = "studio" if row.get("rooms") == -1 else "apartment"
            commercial_subtype = ""
            address = ""
            district = ""
            latitude = row.get("geo_lat")
            longitude = row.get("geo_lon")
            area_total = row.get("area")
            rooms = row.get("rooms")
            floor = row.get("level")
            floors_total = row.get("levels")
            condition = "good"
            listing_price = row.get("price")
            observed_at = (row.get('date', '') + row.get('time', '')).replace(",", "T") + "Z"
            
            new_row = {
                'listing_id': listing_id,
                'valuation_type': valuation_type,
                'source_name': source_name,
                'source_url': source_url,
                'property_type': property_type,
                'commercial_subtype': commercial_subtype,
                'address': address,
                'district': district,
                'latitude': latitude,
                'longitude': longitude,
                'area_total': area_total,
                'rooms': rooms,
                'floor': floor,
                'floors_total': floors_total,
                'condition': condition,
                'listing_price': listing_price,
                'observed_at': observed_at
            }
            
            writer.writerow(new_row)

def main():
    input_file = 'all_v2.csv'
    output_file = 'new.csv'
    
    try:
        convert_csv_format(input_file, output_file)
        print(f"Конвертация завершена! Результат сохранен в {output_file}")
    except FileNotFoundError:
        print(f"Ошибка: Файл {input_file} не найден")
    except Exception as e:
        print(f"Произошла ошибка: {e}")

if __name__ == "__main__":
    main()
