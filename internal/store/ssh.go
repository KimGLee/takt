package store

// SSHAccess is a directional permission to reach a fleet machine's SSH server.
type SSHAccess struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

func (s *Store) ListSSHAccess() ([]SSHAccess, error) {
	rows, err := s.db.Query(`SELECT source, target FROM ssh_access ORDER BY source, target`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := []SSHAccess{}
	for rows.Next() {
		var grant SSHAccess
		if err := rows.Scan(&grant.Source, &grant.Target); err != nil {
			return nil, err
		}
		grants = append(grants, grant)
	}
	return grants, rows.Err()
}

func (s *Store) HasSSHAccess(grant SSHAccess) (bool, error) {
	var allowed bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM ssh_access WHERE source = ? AND target = ?)`, grant.Source, grant.Target).Scan(&allowed)
	return allowed, err
}

func (s *Store) SetSSHAccess(grant SSHAccess, allow bool) error {
	query := `DELETE FROM ssh_access WHERE source = ? AND target = ?`
	if allow {
		query = `INSERT OR IGNORE INTO ssh_access(source, target) VALUES(?, ?)`
	}
	_, err := s.db.Exec(query, grant.Source, grant.Target)
	return err
}

func (s *Store) RemoveSSHAccess(machine string) error {
	_, err := s.db.Exec(`DELETE FROM ssh_access WHERE source = ? OR target = ?`, machine, machine)
	return err
}
