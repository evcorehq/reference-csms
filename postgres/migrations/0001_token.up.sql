-- The token table of the reference CSMS, in the schema reference_csms.
-- Migrate creates the schema before it runs this file; the CREATE SCHEMA
-- line is here for sqlc, which reads only these files.
--
-- id is the identifier as the operator gave it, at most 255 printable
-- ASCII characters: OCPP 2.1 idToken is identifierString[0..255]
-- (IdTokenType), OCPP 2.0.1 idToken is identifierString[0..36] and
-- OCPP 1.6 idTag is CiString20Type (sections 7.28 and 7.15).
-- id_key is id in lower case and is the key: idTag and idToken are case
-- insensitive, so "ABC" and "abc" are one token.
-- status holds the four authorization statuses that every OCPP version
-- defines with the same meaning.
CREATE SCHEMA IF NOT EXISTS reference_csms;

CREATE TABLE reference_csms.token (
    id text NOT NULL CHECK (id ~ '^[ -~]{1,255}$'),
    id_key text GENERATED ALWAYS AS (lower(id)) STORED PRIMARY KEY,
    status text NOT NULL
        CHECK (status IN ('Accepted', 'Blocked', 'Expired', 'Invalid'))
);
