-- +goose Up
CREATE TABLE vacancy_evidence_generations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    source_name text NOT NULL,
    source_url text NOT NULL,
    artifact_sha256 text NOT NULL,
    retrieved_at timestamp with time zone NOT NULL,
    effective_at timestamp with time zone,
    observed_count integer NOT NULL,
    coverage_verified boolean DEFAULT false NOT NULL,
    validation_note text NOT NULL,
    CONSTRAINT vacancy_evidence_generations_artifact_sha256_check CHECK ((artifact_sha256 ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT vacancy_evidence_generations_coverage_verified_check CHECK ((coverage_verified = false)),
    CONSTRAINT vacancy_evidence_generations_observed_count_check CHECK ((observed_count >= 0)),
    CONSTRAINT vacancy_evidence_generations_source_name_check CHECK ((source_name = ANY
        (ARRAY['vacancy_fixture_structures'::text, 'vacancy_fixture_assessed_value'::text]))),
    CONSTRAINT vacancy_evidence_generations_pkey PRIMARY KEY (id),
    CONSTRAINT vacancy_evidence_generations_source_name_artifact_sha256_key UNIQUE (source_name, artifact_sha256)
);

CREATE TABLE vacancy_structures (
    generation_id uuid NOT NULL,
    feature_id text NOT NULL,
    pin text,
    status text NOT NULL,
    shape geometry(Geometry,3857) NOT NULL,
    CONSTRAINT vacancy_structures_shape_check CHECK ((st_isvalid(shape) AND (NOT st_isempty(shape)) AND
        (st_dimension(shape) = 2))),
    CONSTRAINT vacancy_structures_pkey PRIMARY KEY (generation_id, feature_id),
    CONSTRAINT vacancy_structures_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES vacancy_evidence_generations(id)
);

CREATE TABLE vacancy_assessment_rows (
    generation_id uuid NOT NULL,
    row_id text NOT NULL,
    parcel_number text NOT NULL,
    assessment_year integer NOT NULL,
    category text NOT NULL,
    building_value numeric(16,2),
    CONSTRAINT vacancy_assessment_rows_pkey PRIMARY KEY (generation_id, row_id),
    CONSTRAINT vacancy_assessment_rows_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES vacancy_evidence_generations(id)
);

CREATE TABLE vacancy_live_generations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    source_name text NOT NULL,
    capture_id uuid NOT NULL,
    retrieved_at timestamp with time zone NOT NULL,
    observed_count integer NOT NULL,
    coverage_verified boolean DEFAULT false NOT NULL,
    validation_note text NOT NULL,
    normalized_sha256 text DEFAULT ''::text NOT NULL,
    normalizer_version text DEFAULT ''::text NOT NULL,
    parser_admission_verified boolean DEFAULT false NOT NULL,
    parser_manifest_sha256 bytea,
    temporal_uncertain boolean DEFAULT false NOT NULL,
    CONSTRAINT vacancy_live_generations_coverage_verified_check CHECK ((coverage_verified = false)),
    CONSTRAINT vacancy_live_generations_observed_count_check CHECK ((observed_count >= 0)),
    CONSTRAINT vacancy_live_generations_source_name_check CHECK ((source_name = ANY
        (ARRAY['union_structures_171'::text, 'union_assessed_value_0'::text]))),
    CONSTRAINT vacancy_live_generations_capture_id_key UNIQUE (capture_id),
    CONSTRAINT vacancy_live_generations_pkey PRIMARY KEY (id),
    CONSTRAINT vacancy_live_generations_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id)
);

CREATE TABLE vacancy_live_structures (
    generation_id uuid NOT NULL,
    ordinal integer NOT NULL,
    object_id text NOT NULL,
    outline_id text,
    pin text,
    status text,
    geometry jsonb NOT NULL,
    source_crs integer NOT NULL,
    CONSTRAINT vacancy_live_structures_pkey PRIMARY KEY (generation_id, ordinal),
    CONSTRAINT vacancy_live_structures_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES vacancy_live_generations(id)
);

CREATE TABLE vacancy_live_assessments (
    generation_id uuid NOT NULL,
    ordinal integer NOT NULL,
    object_id text,
    parcel_number text NOT NULL,
    parcel_year integer,
    assess_category text,
    market_building numeric(16,2),
    market_land numeric(16,2),
    market_total numeric(16,2),
    CONSTRAINT vacancy_live_assessments_pkey PRIMARY KEY (generation_id, ordinal),
    CONSTRAINT vacancy_live_assessments_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES vacancy_live_generations(id)
);

CREATE TABLE vacancy_latest_observations (
    source_name text NOT NULL,
    capture_id uuid NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    CONSTRAINT vacancy_latest_observations_source_name_check CHECK ((source_name = ANY
        (ARRAY['union_structures_171'::text, 'union_assessed_value_0'::text]))),
    CONSTRAINT vacancy_latest_observations_pkey PRIMARY KEY (source_name),
    CONSTRAINT vacancy_latest_observations_capture_id_fkey FOREIGN KEY (capture_id) REFERENCES ingest_captures(id)
);

CREATE TABLE vacancy_live_shapes (
    generation_id uuid NOT NULL,
    ordinal integer NOT NULL,
    shape geometry(MultiPolygon,3857),
    CONSTRAINT vacancy_live_shapes_pkey PRIMARY KEY (generation_id, ordinal),
    CONSTRAINT vacancy_live_shapes_generation_id_fkey FOREIGN KEY (generation_id) REFERENCES vacancy_live_generations(id)
);

-- +goose StatementBegin
CREATE FUNCTION vacancy_arcgis_polygon(rings jsonb, source_crs integer) RETURNS geometry
    LANGUAGE plpgsql IMMUTABLE
    AS $$
DECLARE
 pieces geometry[] := ARRAY[]::geometry[];
 parents integer[] := ARRAY[]::integer[];
 polygons geometry[] := ARRAY[]::geometry[];
 ring jsonb;
 position jsonb;
 piece geometry;
 holes geometry[];
 i integer;
 j integer;
 parent integer;
 depth integer;
 closest double precision;
 result geometry;
BEGIN
 IF source_crs IS NULL OR source_crs NOT IN (3857,102100)
    OR rings IS NULL OR jsonb_typeof(rings)<>'array'
    OR jsonb_array_length(rings)=0 THEN
  RETURN NULL;
 END IF;
 FOR ring IN SELECT value FROM jsonb_array_elements(rings) LOOP
  IF jsonb_typeof(ring)<>'array' OR jsonb_array_length(ring)<4
     OR ring->0 IS DISTINCT FROM ring->(jsonb_array_length(ring)-1) THEN
   RETURN NULL;
  END IF;
  FOR position IN SELECT value FROM jsonb_array_elements(ring) LOOP
   IF jsonb_typeof(position)<>'array' OR jsonb_array_length(position)<>2
      OR jsonb_typeof(position->0)<>'number' OR jsonb_typeof(position->1)<>'number' THEN
    RETURN NULL;
   END IF;
  END LOOP;
  piece := ST_SetSRID(ST_GeomFromGeoJSON(jsonb_build_object(
    'type','Polygon','coordinates',jsonb_build_array(ring))::text),3857);
  IF ST_NDims(piece)<>2 OR NOT ST_IsValid(piece) OR ST_IsEmpty(piece)
     OR ST_Area(piece)<=0 OR NOT ST_Area(piece)< 'Infinity'::double precision THEN
   RETURN NULL;
  END IF;
  pieces := array_append(pieces,piece);
 END LOOP;
 -- Boundaries must not touch/cross. Interior overlap is legal only when
 -- one entire ring is inside another; vertices alone cannot prove containment.
 FOR i IN 1..array_length(pieces,1) LOOP
  parent := NULL;
  closest := 'Infinity'::double precision;
  depth := 0;
  FOR j IN 1..array_length(pieces,1) LOOP
   IF i=j THEN CONTINUE; END IF;
   IF ST_Intersects(ST_Boundary(pieces[i]),ST_Boundary(pieces[j])) THEN
    RETURN NULL;
   END IF;
   IF ST_Contains(pieces[j],pieces[i]) THEN
    depth := depth+1;
    IF ST_Area(pieces[j])<closest THEN
     closest := ST_Area(pieces[j]);
     parent := j;
    END IF;
   ELSIF ST_Intersects(pieces[i],pieces[j]) AND NOT ST_Contains(pieces[i],pieces[j]) THEN
    RETURN NULL;
   END IF;
  END LOOP;
  -- A shell has even nesting depth. Its direct children are its holes.
  parents := array_append(parents,parent);
 END LOOP;
 FOR i IN 1..array_length(pieces,1) LOOP
  depth := 0;
  FOR j IN 1..array_length(pieces,1) LOOP
   IF i<>j AND ST_Contains(pieces[j],pieces[i]) THEN depth := depth+1; END IF;
  END LOOP;
  IF depth%2=0 THEN
   holes := ARRAY[]::geometry[];
   FOR j IN 1..array_length(pieces,1) LOOP
    IF parents[j]=i THEN holes := array_append(holes,ST_ExteriorRing(pieces[j])); END IF;
   END LOOP;
   polygons := array_append(polygons,ST_MakePolygon(ST_ExteriorRing(pieces[i]),holes));
  END IF;
 END LOOP;
 result := ST_Multi(ST_Collect(polygons));
 IF NOT ST_IsValid(result) OR ST_IsEmpty(result) OR ST_Area(result)<=0 THEN RETURN NULL; END IF;
 RETURN result;
EXCEPTION WHEN OTHERS THEN
 -- A malformed ring is unknown evidence, never an absent footprint.
 RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE INDEX vacancy_assessment_rows_key_idx ON vacancy_assessment_rows USING btree (generation_id, parcel_number);

CREATE INDEX vacancy_live_assessments_generation_parcel_av_idx ON vacancy_live_assessments USING btree
        (generation_id, parcel_number, parcel_year, assess_category);

CREATE INDEX vacancy_live_assessments_parcel_idx ON vacancy_live_assessments USING btree (parcel_number);

CREATE INDEX vacancy_live_shapes_gist ON vacancy_live_shapes USING gist (shape);

CREATE INDEX vacancy_live_structures_generation_pin_idx ON vacancy_live_structures USING btree (generation_id, pin);

CREATE INDEX vacancy_structures_shape_idx ON vacancy_structures USING gist (shape);

-- +goose StatementBegin
CREATE FUNCTION vacancy_invalidate_changed_shapes() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF OLD.normalized_sha256 IS DISTINCT FROM NEW.normalized_sha256
  OR OLD.normalizer_version IS DISTINCT FROM NEW.normalizer_version
  OR OLD.observed_count IS DISTINCT FROM NEW.observed_count THEN
  DELETE FROM vacancy_live_shapes WHERE generation_id=OLD.id;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER vacancy_invalidate_changed_shapes_trigger BEFORE UPDATE ON vacancy_live_generations FOR EACH ROW
        EXECUTE FUNCTION vacancy_invalidate_changed_shapes();

-- +goose Down
-- The fresh-only baseline must never discard retained records or weaken write guards.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'fresh database baseline cannot be downgraded';
END $$;
-- +goose StatementEnd
