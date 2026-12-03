package store

import (
	"context"
	"sort"
	"strings"
	"time"
)

func (s *Store) Footprints(ctx context.Context, carID int) (Footprints, error) {
	result := Footprints{
		Provinces: make([]FootprintProvince, 0, 16),
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT
			count(*),
			coalesce(sum(distance), 0),
			min(start_date),
			max(start_date)
		FROM drives
		WHERE car_id = $1`, carID).Scan(
		&result.Summary.TotalDrives,
		&result.Summary.DistanceKM,
		&result.Summary.FirstDriveAt,
		&result.Summary.LastDriveAt,
	); err != nil {
		return Footprints{}, err
	}

	provinces, err := s.footprintProvinces(ctx, carID)
	if err != nil {
		return Footprints{}, err
	}
	result.Provinces = provinces
	result.Summary.ProvinceCount = len(provinces)
	for _, province := range provinces {
		result.Summary.CityCount += len(province.Cities)
	}

	return result, nil
}

func (s *Store) footprintProvinces(ctx context.Context, carID int) ([]FootprintProvince, error) {
	rows, err := s.pool.Query(ctx, `
		WITH endpoints AS (
			SELECT start_date AS visited_at, start_address_id AS address_id
			FROM drives
			WHERE car_id = $1 AND start_address_id IS NOT NULL
			UNION ALL
			SELECT coalesce(end_date, start_date), end_address_id
			FROM drives
			WHERE car_id = $1 AND end_address_id IS NOT NULL
		)
		SELECT
			e.visited_at,
			coalesce(nullif(btrim(a.state), ''), '未知省份') AS province,
			coalesce(
				nullif(btrim(a.city), ''),
				nullif(btrim(a.county), ''),
				'未知城市'
			) AS city,
			coalesce(a.display_name, '') AS display_name,
			a.latitude::float8,
			a.longitude::float8
		FROM endpoints e
		JOIN addresses a ON a.id = e.address_id
		ORDER BY e.visited_at DESC`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type cityAccumulator struct {
		visitDays    map[string]struct{}
		lastVisited  time.Time
		latitudeSum  float64
		longitudeSum float64
		pointCount   int
	}
	type provinceAccumulator struct {
		cities map[string]*cityAccumulator
	}

	provinceByName := make(map[string]*provinceAccumulator)
	for rows.Next() {
		var (
			visitedAt    time.Time
			provinceName string
			rawCity      string
			displayName  string
			latitude     *float64
			longitude    *float64
		)
		if err := rows.Scan(
			&visitedAt,
			&provinceName,
			&rawCity,
			&displayName,
			&latitude,
			&longitude,
		); err != nil {
			return nil, err
		}
		cityName := deriveCityName(provinceName, rawCity, displayName)
		province, ok := provinceByName[provinceName]
		if !ok {
			province = &provinceAccumulator{
				cities: make(map[string]*cityAccumulator),
			}
			provinceByName[provinceName] = province
		}
		city, ok := province.cities[cityName]
		if !ok {
			city = &cityAccumulator{visitDays: make(map[string]struct{})}
			province.cities[cityName] = city
		}
		city.visitDays[visitedAt.In(s.loc).Format("2006-01-02")] = struct{}{}
		if visitedAt.After(city.lastVisited) {
			city.lastVisited = visitedAt
		}
		if latitude != nil && longitude != nil {
			city.latitudeSum += *latitude
			city.longitudeSum += *longitude
			city.pointCount++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	provinces := make([]FootprintProvince, 0, len(provinceByName))
	for provinceName, province := range provinceByName {
		cities := make([]FootprintCity, 0, len(province.cities))
		for cityName, city := range province.cities {
			lastVisited := normalizeTime(city.lastVisited)
			item := FootprintCity{
				Name:        cityName,
				Visits:      len(city.visitDays),
				LastVisited: &lastVisited,
			}
			if city.pointCount > 0 {
				latitude := city.latitudeSum / float64(city.pointCount)
				longitude := city.longitudeSum / float64(city.pointCount)
				item.Latitude = &latitude
				item.Longitude = &longitude
			}
			cities = append(cities, item)
		}
		sort.SliceStable(cities, func(i, j int) bool {
			return cityLastVisited(cities[i]).After(cityLastVisited(cities[j]))
		})
		provinces = append(provinces, FootprintProvince{
			Name:   provinceName,
			Cities: cities,
		})
	}
	sort.SliceStable(provinces, func(i, j int) bool {
		return provinceLastVisited(provinces[i]).After(provinceLastVisited(provinces[j]))
	})
	return provinces, nil
}

func deriveCityName(province, fallback, displayName string) string {
	switch province {
	case "北京市", "上海市", "天津市", "重庆市":
		return province
	}
	parts := strings.Split(displayName, ",")
	for index := len(parts) - 1; index >= 0; index-- {
		if strings.TrimSpace(parts[index]) != province {
			continue
		}
		if index > 0 {
			if city := strings.TrimSpace(parts[index-1]); city != "" {
				return city
			}
		}
		break
	}
	return fallback
}

func cityLastVisited(city FootprintCity) time.Time {
	if city.LastVisited == nil {
		return time.Time{}
	}
	return *city.LastVisited
}

func provinceLastVisited(province FootprintProvince) time.Time {
	var latest time.Time
	for _, city := range province.Cities {
		if visited := cityLastVisited(city); visited.After(latest) {
			latest = visited
		}
	}
	return latest
}
