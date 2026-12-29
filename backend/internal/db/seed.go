package db

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"campaign-composer/internal/segment"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	femaleNames = strings.Fields("Ayşe Fatma Emine Hatice Zeynep Elif Merve Büşra Esra Selin Derya Gizem İrem Ceren Pınar Şeyma Özge Tuğba Nazlı Gülşah Defne Ece Buse Sude Melike")
	maleNames   = strings.Fields("Mehmet Mustafa Ahmet Ali Hüseyin Hasan İbrahim Murat Ömer Yusuf Emre Burak Can Serkan Onur Kerem Barış Tolga Çağlar Oğuzhan Uğur Kaan Deniz Efe Abdurrahman")
	lastNames   = strings.Fields("Yılmaz Kaya Demir Çelik Şahin Yıldız Yıldırım Öztürk Aydın Özdemir Arslan Doğan Kılıç Aslan Çetin Kara Koç Kurt Özkan Şimşek Polat Korkmaz Güneş Erdoğan Bulut")
	// Repeated entries weight the big cities.
	seedCities = strings.Fields("Istanbul Istanbul Istanbul Istanbul Istanbul Ankara Ankara Izmir Izmir Bursa Antalya Adana Konya Gaziantep Kocaeli Mersin Eskişehir Samsun Trabzon Muğla")
	categories = []string{"electronics", "fashion", "beauty", "home", "sports", "books"}
)

// Seed fills an empty database with n fake users and their behaviour. The random
// source is fixed, so every installation gets the same people; dates are
// relative to now, so "last 30 days" is meaningful on first start.
func Seed(ctx context.Context, pool *pgxpool.Pool, n int) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727002)`); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&exists); err != nil || exists {
			return err
		}
		rng := rand.New(rand.NewPCG(2026, 1))
		now := time.Now()
		ago := func(maxDays int) time.Time {
			return now.Add(-time.Duration(rng.Int64N(int64(maxDays) * int64(24*time.Hour))))
		}
		users := make([][]any, n)
		joined := make([]time.Time, n)
		for i := range users {
			gender, first := "female", femaleNames[rng.IntN(len(femaleNames))]
			if rng.IntN(2) == 0 {
				gender, first = "male", maleNames[rng.IntN(len(maleNames))]
			}
			last := lastNames[rng.IntN(len(lastNames))]
			joined[i] = ago(3 * 365)
			email := fmt.Sprintf("%s.%s%d@example.com", segment.Fold(first), segment.Fold(last), i+1)
			if rng.IntN(100) == 0 {
				first = "" // some profiles have no name; personalization must cope
			}
			language := "tr"
			if (i+1)%5 == 0 { // the same users as in migration 003
				language = "en"
			}
			users[i] = []any{
				first, last, email,
				fmt.Sprintf("+90500%07d", i+1), // unassigned prefix, never a real number
				seedCities[rng.IntN(len(seedCities))], gender,
				now.AddDate(-18-rng.IntN(50), 0, -rng.IntN(365)),
				rng.IntN(100) < 68, rng.IntN(100) < 80, joined[i], language,
			}
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"users"},
			[]string{"first_name", "last_name", "email", "phone", "city", "gender", "birth_date", "sms_consent", "email_consent", "created_at", "preferred_language"},
			pgx.CopyFromRows(users)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM users ORDER BY id`)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		var events [][]any
		for i, id := range ids {
			add := func(typ, cat string, amount int, at time.Time) {
				if at.After(joined[i]) {
					events = append(events, []any{id, typ, cat, amount, at})
				}
			}
			for range rng.IntN(8) {
				add("visit", categories[rng.IntN(len(categories))], 0, ago(180))
			}
			for range rng.IntN(5) {
				cat, at := categories[rng.IntN(len(categories))], ago(180)
				add("add_to_cart", cat, 0, at)
				if bought := at.Add(time.Duration(rng.IntN(48)) * time.Hour); rng.IntN(100) < 45 && bought.Before(now) {
					add("purchase", cat, 100+rng.IntN(4900), bought)
				}
			}
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"events"},
			[]string{"user_id", "type", "category", "amount", "occurred_at"}, pgx.CopyFromRows(events))
		return err
	})
}
