package area

import (
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestGenerateAreaCodeNameUsesOnlyVillageName(t *testing.T) {
	request := ResolveAdminAreaRequest{
		NameVillage:     "Desa Sedayu",
		NameSubdistrict: "Turen",
		NameCity:        "Kabupaten Malang",
	}

	if got, want := generateAreaCodeName(request), "SED"; got != want {
		t.Fatalf("generateAreaCodeName() = %q, want %q", got, want)
	}

	request.NameSubdistrict = "Kepanjen"
	request.NameCity = "Kota Batu"
	if got, want := generateAreaCodeName(request), "SED"; got != want {
		t.Fatalf("generateAreaCodeName() after changing district/city = %q, want %q", got, want)
	}
}

func TestAreaResolutionLockNameNormalizesAreaNames(t *testing.T) {
	first := ResolveAdminAreaRequest{
		NameCity:        "Kabupaten Malang",
		NameSubdistrict: "Turen",
		NameVillage:     "Sedayu",
	}
	sameArea := ResolveAdminAreaRequest{
		NameCity:        " kabupaten malang ",
		NameSubdistrict: "TUREN",
		NameVillage:     "sedayu",
	}
	differentArea := sameArea
	differentArea.NameVillage = "Talangsuko"

	if areaResolutionLockName(first) != areaResolutionLockName(sameArea) {
		t.Fatal("equivalent area names should use the same resolution lock")
	}
	if areaResolutionLockName(first) == areaResolutionLockName(differentArea) {
		t.Fatal("different areas should use different resolution locks")
	}
}

func TestAreaNameVariantsMatchAdministrativePrefixes(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		prefixes []string
		want     string
	}{
		{
			name:     "regency",
			value:    "Kabupaten Malang",
			prefixes: []string{"KABUPATEN", "KOTA"},
			want:     "malang",
		},
		{
			name:     "village",
			value:    "Desa Talok",
			prefixes: []string{"DESA", "KELURAHAN"},
			want:     "talok",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, variant := range areaNameVariants(test.value, test.prefixes...) {
				if variant == test.want {
					return
				}
			}
			t.Fatalf("areaNameVariants() = %v, want it to contain %q", areaNameVariants(test.value, test.prefixes...), test.want)
		})
	}
}

func TestAreaResolutionSessionKeepsLockConnectionWithoutQueryError(t *testing.T) {
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "root:root@tcp(127.0.0.1:3306)/test",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("open GORM DB: %v", err)
	}

	connection := db.Session(&gorm.Session{NewDB: true})

	session := areaResolutionSession(connection)
	if session.Error != nil {
		t.Fatalf("new area resolution session inherited error %v", session.Error)
	}
	if session == connection {
		t.Fatal("area resolution query reused its lock connection handle")
	}
	if session.Statement.ConnPool != connection.Statement.ConnPool {
		t.Fatal("new area resolution session did not keep the lock connection")
	}

	session.Error = gorm.ErrRecordNotFound
	nextSession := areaResolutionSession(connection)
	if nextSession.Error != nil {
		t.Fatalf("subsequent area resolution session inherited error %v", nextSession.Error)
	}
	if _, err := db.DB(); err != nil {
		t.Fatalf("area resolution session changed the shared database handle: %v", err)
	}
}
