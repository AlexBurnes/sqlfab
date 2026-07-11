package migration

import (
	"database/sql"
	"fmt"

	go_ora "github.com/sijms/go-ora/v2"
)

// ConnectOracle opens a connection to source using go-ora - a pure-Go
// implementation of the Oracle wire protocol. Unlike godror, it needs no
// CGO and no Oracle Instant Client, so a binary built with
// CGO_ENABLED=0 stays fully static and runs unmodified across Linux
// distributions (build on Ubuntu 24.04, run on CentOS 6 - the actual
// deployment constraint here).
//
// source.Base is a tnsnames.ora alias (the Svyazcom db.conf convention),
// resolved via tnsnamesPath before connecting - go-ora does not read
// tnsnames.ora itself.
func ConnectOracle(source SourceConfig, tnsnamesPath string) (*sql.DB, error) {
	desc, err := ResolveTNSAlias(tnsnamesPath, source.Base)
	if err != nil {
		return nil, fmt.Errorf("resolve tns alias %q: %w", source.Base, err)
	}
	url := go_ora.BuildUrl(desc.Host, desc.Port, desc.ServiceName, source.User, source.Pswd, nil)
	db, err := sql.Open("oracle", url)
	if err != nil {
		return nil, fmt.Errorf("open oracle connection: %w", err)
	}
	return db, nil
}
