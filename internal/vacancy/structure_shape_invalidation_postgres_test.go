//go:build postgres

package vacancy

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStructureShapeInvalidation(t *testing.T) {
	t.Setenv("VACANCY_SOURCE_POLICY_PATH", "testdata/source_policy.json")
	ctx := context.Background()
	dsn := os.Getenv("API_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("API_TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var db string
	if err = pool.QueryRow(ctx, `SELECT current_database()`).Scan(&db); err != nil || !strings.HasPrefix(db, "landman_api_test_") {
		t.Fatalf("requires disposable database: %s (%v)", db, err)
	}

	raw, err := os.ReadFile("testdata/publication.sql")
	if err != nil {
		t.Fatal(err)
	}
	fixture := strings.ReplaceAll(string(raw), "vacancy-test-", "vacancy-shape-")
	fixture = strings.ReplaceAll(fixture, "vacancy-publication-test", "vacancy-shape-publication-test")
	fixture = strings.ReplaceAll(fixture, "ST_MakeEnvelope(0,0,10,10,3857)", "ST_MakeEnvelope(1000,0,1010,10,3857)")
	fixture = strings.ReplaceAll(fixture, "ST_MakeEnvelope(10,0,20,10,3857)", "ST_MakeEnvelope(1010,0,1020,10,3857)")
	fixture = strings.ReplaceAll(fixture, "ST_MakeEnvelope(20,0,30,10,3857)", "ST_MakeEnvelope(1020,0,1030,10,3857)")
	fixture = strings.ReplaceAll(fixture, `[[[10,1],[15,1],[15,5],[10,5],[10,1]]]`, `[[[1010,1],[1015,1],[1015,5],[1010,5],[1010,1]]]`)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollbackUpgradeTest(t, ctx, tx)
	if _, err = tx.Exec(ctx, fixture); err != nil {
		t.Fatal("seed structure shape fixture: ", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal("commit structure shape fixture: ", err)
	}
	if err = Publish(ctx, pool); err != nil {
		t.Fatal("initial publish: ", err)
	}

	var genID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM vacancy_live_generations WHERE capture_id=(SELECT capture_id FROM vacancy_latest_observations WHERE source_name='union_structures_171')`).Scan(&genID); err != nil {
		t.Fatal(err)
	}
	assertCounts := func(label string, wantShapes int, wantAdmitted bool, wantAssessments int) {
		t.Helper()
		var shapes, assessments int
		var admitted bool
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_shapes WHERE generation_id=$1::uuid`, genID).Scan(&shapes); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_live_validation WHERE generation_id=$1::uuid)`, genID).Scan(&admitted); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE structure_generation=$1::uuid`, genID).Scan(&assessments); err != nil {
			t.Fatal(err)
		}
		if shapes != wantShapes || admitted != wantAdmitted || assessments != wantAssessments {
			t.Fatalf("%s: shapes=%d admitted=%t assessments=%d, want %d/%t/%d", label, shapes, admitted, assessments, wantShapes, wantAdmitted, wantAssessments)
		}
	}

	// Baseline: shape exists and generation is admitted.
	var initialAssessments int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE structure_generation=$1::uuid`, genID).Scan(&initialAssessments); err != nil || initialAssessments == 0 {
		t.Fatalf("expected published assessments: %d (%v)", initialAssessments, err)
	}
	assertCounts("baseline", 1, true, initialAssessments)

	// No-op UPDATE preserves shapes, admission, and assessments.
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_structures SET geometry=geometry WHERE generation_id=$1::uuid`, genID); err != nil {
		t.Fatal(err)
	}
	assertCounts("no-op update", 1, true, initialAssessments)

	// Unadmitted INSERT must not delete vacancy_assessments.
	guard, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollbackUpgradeTest(t, ctx, guard)
	var unadmittedGen string
	if err = guard.QueryRow(ctx, `WITH c AS (
INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
VALUES('union_structures_171',now(),convert_to('{}','UTF8'),decode(repeat('b',64),'hex'),'local',now()) RETURNING id,source_name,observed_at)
INSERT INTO vacancy_live_generations(source_name,capture_id,retrieved_at,observed_count,validation_note,normalized_sha256,normalizer_version)
SELECT source_name,id,observed_at,1,'unadmitted shape fixture',repeat('f',64),'vacancy-rows-v1' FROM c RETURNING id::text`).Scan(&unadmittedGen); err != nil {
		t.Fatal(err)
	}
	if _, err = guard.Exec(ctx, `CREATE FUNCTION vacancy_test_forbid_struct_derived_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'unexpected derived-table delete'; END $$;
CREATE TRIGGER vacancy_test_forbid_struct_derived_delete_trigger BEFORE DELETE ON vacancy_assessments
FOR EACH STATEMENT EXECUTE FUNCTION vacancy_test_forbid_struct_derived_delete();`); err != nil {
		t.Fatal(err)
	}
	if _, err = guard.Exec(ctx, `INSERT INTO vacancy_live_structures(generation_id,ordinal,object_id,pin,status,source_crs,geometry)
VALUES($1::uuid,1,'unadmitted-1','vacancy-shape-a','existing',3857,'{"rings":[[[1,1],[5,1],[5,5],[1,5],[1,1]]]}'::jsonb)`, unadmittedGen); err != nil {
		t.Fatalf("unadmitted structure insert touched derived assessments: %v", err)
	}
	if _, err = guard.Exec(ctx, `DROP TRIGGER vacancy_test_forbid_struct_derived_delete_trigger ON vacancy_assessments; DROP FUNCTION vacancy_test_forbid_struct_derived_delete()`); err != nil {
		t.Fatal(err)
	}
	if err = guard.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	// INSERT, DELETE, and TRUNCATE on admitted generation clear shapes, admission, and assessments.
	for _, tc := range []struct {
		name string
		sql  string
	}{
		{"insert", `INSERT INTO vacancy_live_structures(generation_id,ordinal,object_id,pin,status,source_crs,geometry) VALUES($1::uuid,2,'2','vacancy-shape-a','existing',3857,'{"rings":[[[1,1],[5,1],[5,5],[1,5],[1,1]]]}'::jsonb)`},
		{"delete", `DELETE FROM vacancy_live_structures WHERE generation_id=$1::uuid AND ordinal=1`},
		{"truncate", `TRUNCATE vacancy_live_structures`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer rollbackUpgradeTest(t, ctx, checkTx)
			if tc.name == "truncate" {
				if _, err = checkTx.Exec(ctx, tc.sql); err != nil {
					t.Fatal(err)
				}
			} else if _, err = checkTx.Exec(ctx, tc.sql, genID); err != nil {
				t.Fatal(err)
			}
			var shapes, assessments int
			var admitted bool
			if err = checkTx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_shapes WHERE generation_id=$1::uuid`, genID).Scan(&shapes); err != nil {
				t.Fatal(err)
			}
			if err = checkTx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vacancy_live_validation WHERE generation_id=$1::uuid)`, genID).Scan(&admitted); err != nil {
				t.Fatal(err)
			}
			if err = checkTx.QueryRow(ctx, `SELECT count(*) FROM vacancy_assessments WHERE structure_generation=$1::uuid`, genID).Scan(&assessments); err != nil {
				t.Fatal(err)
			}
			if shapes != 0 || admitted || assessments != 0 {
				t.Fatalf("%s retained stale state: shapes=%d admitted=%t assessments=%d, want 0/false/0", tc.name, shapes, admitted, assessments)
			}
		})
	}

	// TRUNCATE also clears shapes belonging to an unadmitted generation.
	t.Run("truncate clears unadmitted shapes", func(t *testing.T) {
		checkTx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer rollbackUpgradeTest(t, ctx, checkTx)
		var otherGen string
		if err = checkTx.QueryRow(ctx, `WITH c AS (
INSERT INTO ingest_captures(source_name,observed_at,manifest,manifest_sha256,storage_mode,published_at)
VALUES('union_structures_171',now(),convert_to('{}','UTF8'),decode(repeat('c',64),'hex'),'local',now()) RETURNING id,source_name,observed_at)
INSERT INTO vacancy_live_generations(source_name,capture_id,retrieved_at,observed_count,validation_note,normalized_sha256,normalizer_version)
SELECT source_name,id,observed_at,1,'unadmitted shape truncate fixture',repeat('9',64),'vacancy-rows-v1' FROM c RETURNING id::text`).Scan(&otherGen); err != nil {
			t.Fatal(err)
		}
		if _, err = checkTx.Exec(ctx, `INSERT INTO vacancy_live_shapes(generation_id,ordinal,shape) VALUES($1::uuid,1,ST_Multi(ST_MakeEnvelope(1,1,5,5,3857)))`, otherGen); err != nil {
			t.Fatal(err)
		}
		if _, err = checkTx.Exec(ctx, `TRUNCATE vacancy_live_structures`); err != nil {
			t.Fatal(err)
		}
		var shapes int
		if err = checkTx.QueryRow(ctx, `SELECT count(*) FROM vacancy_live_shapes`).Scan(&shapes); err != nil {
			t.Fatal(err)
		}
		if shapes != 0 {
			t.Fatalf("truncate left %d shape row(s)", shapes)
		}
	})

	// In-place geometry UPDATE preserving row count must clear cached shapes so Publish rebuilds them.
	if _, err = pool.Exec(ctx, `UPDATE vacancy_live_structures SET pin='vacancy-shape-a',geometry='{"rings":[[[1001,1],[1005,1],[1005,5],[1001,5],[1001,1]]]}'::jsonb WHERE generation_id=$1::uuid AND ordinal=1`, genID); err != nil {
		t.Fatal(err)
	}
	assertCounts("after in-place geometry update", 0, false, 0)

	if err = Publish(ctx, pool); err != nil {
		t.Fatal("republish after in-place geometry update: ", err)
	}
	var rebuiltMatches bool
	if err = pool.QueryRow(ctx, `SELECT ST_Equals(shape,ST_Multi(ST_MakeEnvelope(1001,1,1005,5,3857))) FROM vacancy_live_shapes WHERE generation_id=$1::uuid AND ordinal=1`, genID).Scan(&rebuiltMatches); err != nil || !rebuiltMatches {
		t.Fatalf("rebuilt shape does not match updated geometry: matches=%t err=%v", rebuiltMatches, err)
	}
	for _, want := range []struct{ pid, tier string }{
		{"vacancy-shape-a", "conflict"},
		{"vacancy-shape-b", "conflict"},
	} {
		var tier string
		if err = pool.QueryRow(ctx, `SELECT a.tier FROM vacancy_assessments a JOIN parcels p ON p.id=a.parcel_id WHERE p.source_parcel_id=$1`, want.pid).Scan(&tier); err != nil || tier != want.tier {
			t.Fatalf("parcel %s tier=%q want %q: %v", want.pid, tier, want.tier, err)
		}
	}
}
