package faq

import (
	"testing"

	"skripsi-be/internal/models/entities"
)

func TestMatchArticles(t *testing.T) {
	articles := []FAQDTO{
		{Steps: []string{"Cek patchcord"}, FAQArticle: entities.FAQArticle{Category: "Koneksi", Title: "Lampu LOS Merah", Keywords: "los,merah,offline", SortOrder: 1}},
		{Steps: []string{"Bayar via VA"}, FAQArticle: entities.FAQArticle{Category: "Pembayaran", Title: "Cara Bayar Tagihan", Keywords: "bayar,tagihan,va", SortOrder: 2}},
	}
	matched := MatchArticles("lampu LOS merah modem saya mati", articles)
	if len(matched) == 0 || matched[0].Title != "Lampu LOS Merah" {
		t.Fatalf("expected Lampu LOS Merah as top match, got %+v", matched)
	}
	none := MatchArticles("asdfghjkl qwertz", articles)
	if len(none) != 0 {
		t.Fatalf("expected 0 matches for nonsense query, got %+v", none)
	}
}
