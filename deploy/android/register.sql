BEGIN;
LOCK TABLE configurations, applications IN SHARE ROW EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM applications WHERE pkg = 'com.hmdm.launcher')
        OR NOT EXISTS (SELECT 1 FROM configurations WHERE id = 1 AND customerid = 1
            AND mainappid IS NULL AND COALESCE(launcherurl, '') = '') THEN
        RAISE EXCEPTION 'Android launcher configuration changed during installation';
    END IF;
END $$;

INSERT INTO applications (pkg, name, customerid)
VALUES ('com.hmdm.launcher', 'Singularity MDM', 1)
RETURNING id AS app_id \gset
INSERT INTO applicationversions (applicationid, version, versioncode, url, apkhash)
VALUES (:app_id, :'version', :'code', :'url', :'digest')
RETURNING id AS version_id \gset
UPDATE applications SET latestversion = :version_id WHERE id = :app_id;
UPDATE configurations SET mainappid = :version_id,
    eventreceivingcomponent = 'com.hmdm.launcher.AdminReceiver', pushoptions = 'polling'
WHERE id = 1 AND customerid = 1;
INSERT INTO configurationapplications (configurationid, applicationid, applicationversionid)
VALUES (1, :app_id, :version_id);
COMMIT;
