package store

// ownersBefore keeps, of each file that stopped being someone's while a legal
// hold was there, whose it was and until when: given to another person by its
// owner or an administrator, or moved into a shared drive with all a folder
// holds. A hold goes on keeping what was a held person's since it was placed,
// whoever has it now (v3/vault_keep.go). It is written by the change of owner
// itself, whatever makes it, and goes with the file. With no hold there is
// nothing to write: one placed later is of what people own then.
//
// What changed hands before this was kept is read back, since the first of the
// holds there are now, as nothing before is any hold's: from the history, which
// says who gave what to whom, and what went into a shared drive — it and what is
// in it were their makers', or whoever's they were last given to — and from the
// administrators' log, which says whose a file was at each thing done to it.
// Left out is what those no longer tell: a file taken out since of a folder that
// went, with nothing done to it from the hold until then, and what was already
// let go of for good.
const ownersBefore = `
CREATE TABLE owners_before (
	file_id    TEXT NOT NULL,
	user_id    TEXT NOT NULL,
	until_time TEXT NOT NULL,
	PRIMARY KEY (file_id, user_id)
) WITHOUT ROWID;
CREATE INDEX owners_before_user ON owners_before(user_id, until_time);
INSERT INTO owners_before (file_id, user_id, until_time)
	WITH RECURSIVE inside(id, time) AS (
		SELECT a.file_id, MAX(a.time) FROM activities a WHERE a.action = 'move' AND a.drive_id IS NULL AND a.time >= (SELECT MIN(created_time) FROM vault_holds)
			AND EXISTS (SELECT 1 FROM activity_places p JOIN drives d ON d.id = p.place_id WHERE p.activity_id = a.id) GROUP BY a.file_id
		UNION SELECT f.id, i.time FROM inside i JOIN files f ON f.parent_id = i.id
		UNION SELECT f.id, i.time FROM inside i JOIN purged_files f ON f.parent_id = i.id)
	SELECT w.file_id, w.user_id, MAX(w.time) FROM (
		SELECT a.file_id, substr(json_extract(a.detail, '$.removedPermissions[0].user.knownUser.personName'), 8) AS user_id, a.time FROM activities a
			WHERE a.action = 'permissionChange' AND a.time >= (SELECT MIN(created_time) FROM vault_holds)
			AND json_extract(a.detail, '$.removedPermissions[0].role') = 'OWNER'
			AND json_extract(a.detail, '$.removedPermissions[0].user.knownUser.personName') LIKE 'people/%'
		UNION ALL SELECT l.file_id, m.user_id, l.time FROM log_events l JOIN members m ON m.email_address = l.owner COLLATE NOCASE
			WHERE l.time >= (SELECT MIN(created_time) FROM vault_holds) AND l.log = 'drive' AND l.file_id <> '' AND l.drive_id = '' AND l.owner <> ''
		UNION ALL SELECT i.id, COALESCE(
			(SELECT substr(json_extract(a.detail, '$.addedPermissions[0].user.knownUser.personName'), 8) FROM activities a WHERE a.file_id = i.id
				AND a.action = 'permissionChange' AND json_extract(a.detail, '$.addedPermissions[0].role') = 'OWNER' ORDER BY a.id DESC LIMIT 1),
			(SELECT a.actor_id FROM activities a WHERE a.file_id = i.id AND a.action = 'create' AND a.drive_id IS NULL LIMIT 1)), i.time FROM inside i) w
	JOIN (SELECT id, owner_id FROM files UNION ALL SELECT id, owner_id FROM purged_files) f ON f.id = w.file_id
	WHERE w.user_id IS NOT NULL AND f.owner_id IS NOT w.user_id GROUP BY w.file_id, w.user_id;
CREATE TRIGGER owners_before_on_owner AFTER UPDATE OF owner_id ON files
	WHEN OLD.owner_id IS NOT NULL AND NEW.owner_id IS NOT OLD.owner_id AND EXISTS (SELECT 1 FROM vault_holds) BEGIN
	INSERT INTO owners_before (file_id, user_id, until_time) VALUES (OLD.id, OLD.owner_id, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		ON CONFLICT (file_id, user_id) DO UPDATE SET until_time = excluded.until_time;
END;
`
