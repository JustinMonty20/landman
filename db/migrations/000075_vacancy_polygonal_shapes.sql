-- +goose Up
-- The old cache contains NULLs for all multi-ring features and Polygon values
-- for single rings. Fence publishers and readers while invalidating both cache
-- and every previously published tier; raw captures and approvals remain intact.
LOCK TABLE vacancy_live_shapes, vacancy_assessments IN ACCESS EXCLUSIVE MODE;
DELETE FROM vacancy_live_shapes;
UPDATE vacancy_parcel_topology SET revision=revision+1 WHERE county_id='union';
ALTER TABLE vacancy_live_shapes ALTER COLUMN shape TYPE geometry(MultiPolygon,3857)
 USING ST_Multi(shape);

-- +goose StatementBegin
CREATE FUNCTION vacancy_arcgis_polygon(rings jsonb, source_crs integer)
RETURNS geometry(MultiPolygon,3857) LANGUAGE plpgsql IMMUTABLE AS $$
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

-- +goose Down
LOCK TABLE vacancy_live_shapes, vacancy_assessments IN ACCESS EXCLUSIVE MODE;
DELETE FROM vacancy_live_shapes;
UPDATE vacancy_parcel_topology SET revision=revision+1 WHERE county_id='union';
ALTER TABLE vacancy_live_shapes ALTER COLUMN shape TYPE geometry(Polygon,3857)
 USING NULL::geometry(Polygon,3857);
DROP FUNCTION vacancy_arcgis_polygon(jsonb,integer);
