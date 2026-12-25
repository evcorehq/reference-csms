-- The group of a token, and the answer that a station gets when it boots.
--
-- group_id is the parentIdTag of OCPP 1.6 and the groupIdToken of OCPP 2.0.1
-- and 2.1. It is NULL for a token without a group.
ALTER TABLE reference_csms.token
    ADD COLUMN group_id text CHECK (group_id ~ '^[ -~]{1,255}$');

-- station_key is the station identity in lower case: two ids that differ only
-- in case name the same station.
-- status holds the registration statuses of every OCPP version.
-- interval_seconds is the interval of the BootNotification response.
CREATE TABLE reference_csms.boot_answer (
    station_key text PRIMARY KEY CHECK (station_key = lower(station_key)),
    status text NOT NULL
        CHECK (status IN ('Accepted', 'Pending', 'Rejected')),
    interval_seconds integer NOT NULL CHECK (interval_seconds >= 0)
);
