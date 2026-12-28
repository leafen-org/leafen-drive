package store

// groupPeople keeps who was in each company group something is shared with
// when the drive last looked, so whoever comes into one or leaves it is told
// what it opened to them, or took from them, in the change log: one line for
// the person and the group (member_id, group_id; removed where they left),
// however much is shared with it, read as each of its items by that person
// alone (v3/groups_follow.go).
const groupPeople = `
CREATE TABLE groups_followed (group_id TEXT PRIMARY KEY) WITHOUT ROWID;
CREATE TABLE group_people (
	group_id TEXT NOT NULL REFERENCES groups_followed(group_id) ON DELETE CASCADE,
	user_id  TEXT NOT NULL,
	PRIMARY KEY (group_id, user_id)
) WITHOUT ROWID;
CREATE INDEX group_people_user ON group_people(user_id);
ALTER TABLE changes ADD COLUMN member_id TEXT;
ALTER TABLE changes ADD COLUMN group_id TEXT;
CREATE INDEX changes_member ON changes(member_id, group_id) WHERE member_id IS NOT NULL;
`
