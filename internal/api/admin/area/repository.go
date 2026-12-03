package area

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"skripsi-be/internal/models/entities"

	"github.com/jinzhu/copier"
	"gorm.io/gorm"
)

type AdminAreaRepositoryInterface interface {
	FindAdminAreaRepository() ([]entities.Areas, error)
	CreateAdminAreaRepository(request CreateAdminAreaRequest) (entities.Areas, error)
	ResolveAdminAreaRepository(request ResolveAdminAreaRequest) (entities.Areas, error)
	FindByIdAdminAreaRepository(request IdAdminAreaRequest) (entities.Areas, error)
	UpdateAdminAreaRepository(request UpdateAdminAreaRequest) (entities.Areas, error)
	DeleteAdminAreaRepository(request IdAdminAreaRequest) (entities.Areas, error)
}

type AdminAreaRepositoryStruct struct {
	db *gorm.DB
}

func NewAdminAreaRepository(db *gorm.DB) *AdminAreaRepositoryStruct {
	return &AdminAreaRepositoryStruct{db}
}

func (r AdminAreaRepositoryStruct) FindAdminAreaRepository() ([]entities.Areas, error) {
	areas := []entities.Areas{}
	tx := r.db.Find(&areas)

	if tx.Error != nil {
		return areas, tx.Error
	}

	return areas, nil
}

func (r AdminAreaRepositoryStruct) FindByIdAdminAreaRepository(request IdAdminAreaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	tx := r.db.First(&area, "id = ?", request.Id)

	if tx.Error != nil {
		return area, tx.Error
	}

	return area, nil
}

func (r AdminAreaRepositoryStruct) CreateAdminAreaRepository(request CreateAdminAreaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	copier.Copy(&area, &request)
	tx := r.db.Create(&area)
	if tx.Error != nil {
		return entities.Areas{}, tx.Error
	}

	return area, nil
}

func (r AdminAreaRepositoryStruct) ResolveAdminAreaRepository(request ResolveAdminAreaRequest) (entities.Areas, error) {
	request.NameCity = strings.TrimSpace(request.NameCity)
	request.NameSubdistrict = strings.TrimSpace(request.NameSubdistrict)
	request.NameVillage = strings.TrimSpace(request.NameVillage)

	var area entities.Areas
	lockName := areaResolutionLockName(request)
	err := r.db.Connection(func(connection *gorm.DB) (operationErr error) {
		acquired, err := scanAreaResolutionLockResult(areaResolutionSession(connection), "SELECT GET_LOCK(?, ?)", lockName, 10)
		if err != nil {
			return fmt.Errorf("failed to lock area resolution: %w", err)
		}
		if !acquired.Valid || acquired.Int64 != 1 {
			return errors.New("timed out waiting to resolve this area")
		}

		defer func() {
			released, err := scanAreaResolutionLockResult(areaResolutionSession(connection), "SELECT RELEASE_LOCK(?)", lockName)
			if err != nil {
				operationErr = errors.Join(operationErr, fmt.Errorf("failed to release area resolution lock: %w", err))
			} else if !released.Valid || released.Int64 != 1 {
				operationErr = errors.Join(operationErr, errors.New("area resolution lock was not released"))
			}
		}()

		err = areaResolutionSession(connection).Where(
			"LOWER(TRIM(name_city)) IN ? AND LOWER(TRIM(name_subdistrict)) IN ? AND LOWER(TRIM(name_village)) IN ?",
			areaNameVariants(request.NameCity, "KABUPATEN ADMINISTRASI", "KOTA ADMINISTRASI", "KABUPATEN", "KOTA", "KAB."),
			areaNameVariants(request.NameSubdistrict, "KECAMATAN", "KEC."),
			areaNameVariants(request.NameVillage, "KELURAHAN", "DESA", "KEL."),
		).First(&area).Error
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		area = entities.Areas{
			NameCity:        request.NameCity,
			NameSubdistrict: request.NameSubdistrict,
			NameVillage:     request.NameVillage,
			CodeName:        generateAreaCodeName(request),
		}
		return areaResolutionSession(connection).Create(&area).Error
	})
	if err != nil {
		return entities.Areas{}, err
	}

	return area, nil
}

func areaResolutionSession(connection *gorm.DB) *gorm.DB {
	base := connection.Session(&gorm.Session{})
	session := base.Session(&gorm.Session{NewDB: true})
	session.Statement.ConnPool = connection.Statement.ConnPool
	return session
}

func scanAreaResolutionLockResult(connection *gorm.DB, query string, args ...interface{}) (sql.NullInt64, error) {
	rows, err := connection.Raw(query, args...).Rows()
	if err != nil {
		return sql.NullInt64{}, err
	}
	if rows == nil {
		return sql.NullInt64{}, errors.New("area resolution lock query returned no rows")
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return sql.NullInt64{}, err
		}
		return sql.NullInt64{}, errors.New("area resolution lock query returned no result")
	}

	var result sql.NullInt64
	if err := rows.Scan(&result); err != nil {
		return sql.NullInt64{}, err
	}
	return result, nil
}

func areaNameVariants(value string, prefixes ...string) []string {
	value = strings.TrimSpace(value)
	normalized := stripAreaNamePrefix(value, prefixes)
	variants := make([]string, 0, len(prefixes)+2)
	addVariant := func(candidate string) {
		candidate = strings.ToLower(strings.TrimSpace(candidate))
		if candidate == "" {
			return
		}
		for _, existing := range variants {
			if existing == candidate {
				return
			}
		}
		variants = append(variants, candidate)
	}

	addVariant(value)
	addVariant(normalized)
	for _, prefix := range prefixes {
		addVariant(prefix + " " + normalized)
	}
	return variants
}

func stripAreaNamePrefix(value string, prefixes []string) string {
	value = strings.TrimSpace(value)
	upperValue := strings.ToUpper(value)
	for _, prefix := range prefixes {
		upperPrefix := strings.ToUpper(prefix)
		if strings.HasPrefix(upperValue, upperPrefix+" ") {
			return strings.TrimSpace(value[len(prefix):])
		}
	}
	return value
}

func areaResolutionLockName(request ResolveAdminAreaRequest) string {
	key := strings.ToLower(strings.TrimSpace(request.NameCity)) + "\x00" +
		strings.ToLower(strings.TrimSpace(request.NameSubdistrict)) + "\x00" +
		strings.ToLower(strings.TrimSpace(request.NameVillage))
	hash := sha256.Sum256([]byte(key))
	return "area:" + hex.EncodeToString(hash[:29])
}

func generateAreaCodeName(request ResolveAdminAreaRequest) string {
	return areaCodeSegment(request.NameVillage, "DESA", "KELURAHAN", "KEL")
}

func areaCodeSegment(value string, prefixes ...string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix+" ") {
			value = strings.TrimSpace(strings.TrimPrefix(value, prefix))
			break
		}
	}

	var segment []rune
	for _, character := range value {
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) {
			continue
		}
		segment = append(segment, character)
		if len(segment) == 3 {
			break
		}
	}
	return string(segment)
}

func (r AdminAreaRepositoryStruct) UpdateAdminAreaRepository(request UpdateAdminAreaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	tx := r.db.First(&area, "id = ?", request.Id)

	if tx.Error != nil {
		return area, tx.Error
	}
	copier.Copy(&area, &request)

	r.db.Save(&area)
	return area, nil
}

func (r AdminAreaRepositoryStruct) DeleteAdminAreaRepository(request IdAdminAreaRequest) (entities.Areas, error) {

	area := entities.Areas{}

	tx := r.db.First(&area, "id = ?", request.Id)
	if tx.Error != nil {
		return area, tx.Error
	}

	tx = r.db.Delete(&area)
	if tx.Error != nil {
		return area, tx.Error
	}
	return area, nil
}
