package store

// Note is a stored note, still sealed.
type Note struct {
	ID        int64
	Sealed    []byte
	Pinned    bool
	UpdatedAt int64
}

// Notes returns every note that is not deleted: pinned first, then newest.
func (s *Store) Notes() ([]Note, error) {
	rows := s.db.Query(`SELECT id, sealed, pinned, updated_at FROM notes
		WHERE deleted_at IS NULL ORDER BY pinned DESC, updated_at DESC, id DESC`)
	defer rows.Close()
	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.Sealed, &n.Pinned, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Note returns one note, deleted or not, so an undo can name it.
func (s *Store) Note(id int64) (n Note, err error) {
	err = s.one(`SELECT id, sealed, pinned, updated_at FROM notes WHERE id = ?`, []any{id},
		&n.ID, &n.Sealed, &n.Pinned, &n.UpdatedAt)
	return n, err
}

// AddNote stores a new note and returns its id.
func (s *Store) AddNote(sealed []byte, at int64) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO notes (sealed, updated_at) VALUES (?, ?)`, sealed, at)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SaveNote replaces a note's contents.
func (s *Store) SaveNote(id int64, sealed []byte, at int64) error {
	return s.change(`UPDATE notes SET sealed = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, sealed, at, id)
}

// PinNote pins or unpins a note.
func (s *Store) PinNote(id int64, pinned bool) error {
	return s.change(`UPDATE notes SET pinned = ? WHERE id = ? AND deleted_at IS NULL`, pinned, id)
}

// DeleteNote hides a note until it is restored or purged.
func (s *Store) DeleteNote(id, at int64) error {
	return s.change(`UPDATE notes SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, at, id)
}

// RestoreNote undoes DeleteNote.
func (s *Store) RestoreNote(id int64) error {
	return s.change(`UPDATE notes SET deleted_at = NULL WHERE id = ?`, id)
}

// PurgeNotes removes for good the notes deleted before a time.
func (s *Store) PurgeNotes(before int64) error {
	_, err := s.db.Exec(`DELETE FROM notes WHERE deleted_at < ?`, before)
	return err
}

// AddImage stores a picture and returns its id.
func (s *Store) AddImage(mime string, sealed []byte, at int64) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO images (mime, sealed, created_at) VALUES (?, ?, ?)`, mime, sealed, at)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Image returns a stored picture, still sealed.
func (s *Store) Image(id int64) (mime string, sealed []byte, err error) {
	err = s.one(`SELECT mime, sealed FROM images WHERE id = ?`, []any{id}, &mime, &sealed)
	return mime, sealed, err
}
