package migration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// migrationTablesDDL creates sqlfab's own migration-tracking tables inside
// the target schema: migration_version (schema/platform version history,
// current = latest row by id/set_dt), migration_file (global registry of
// known migration files, independent of any one schema), and
// migration_apply (per-schema record of which request within which file
// was actually applied here, and its result).
//
// Mirrors roam-support's own platform_migration table (see roam-support/
// sql/migration/migration.oracle.sql: platform_name/platform_version/
// migration_version/migration_index/migration_file_name/migration_sd/
// migration_request/migration_status, "current" = latest row) but
// normalized into three tables - a migration file can target several
// schemas independently, and a schema's own version can diverge from the
// platform's aggregate version (design discussed with Alex, 2026-07-12).
const migrationTablesDDL = `create table migration_version(
    id number generated always as identity (start with 1 increment by 1)
        constraint migration_version_a_pk primary key,
    version varchar2(100) not null,
    set_dt date default sysdate not null
);
comment on table migration_version is 'История версий схемы. Текущая версия - последняя по id/set_dt строка. Первая строка пишется baseline build (версия платформы на момент создания схемы), дальнейшие - при применении миграций';
comment on column migration_version.id is 'Уникальный идентификатор записи';
comment on column migration_version.version is 'Версия платформы/схемы';
comment on column migration_version.set_dt is 'Дата и время, когда эта версия стала текущей';

create table migration_file(
    id number generated always as identity (start with 1 increment by 1)
        constraint migration_file_a_pk primary key,
    file_name varchar2(400) not null unique,
    migration_version varchar2(100) not null,
    registered_dt date default sysdate not null
);
comment on table migration_file is 'Глобальный реестр файлов миграции - вне привязки к конкретной схеме, один файл может применяться к разным схемам независимо';
comment on column migration_file.id is 'Уникальный идентификатор записи';
comment on column migration_file.file_name is 'Полное имя файла скрипта миграции (project-version-release.up/down.sql)';
comment on column migration_file.migration_version is 'Версия миграции, извлечённая из имени файла';
comment on column migration_file.registered_dt is 'Дата, когда файл был впервые зарегистрирован (collect)';

create table migration_apply(
    id number generated always as identity (start with 1 increment by 1)
        constraint migration_apply_a_pk primary key,
    migration_file_id number not null,
    request_index integer not null,
    request_text clob not null,
    applied_dt date default sysdate not null,
    status varchar2(4000) not null,
    constraint migration_apply_a_file_a_fk foreign key (migration_file_id)
        references migration_file (id)
);
comment on table migration_apply is 'Применённые к ЭТОЙ схеме запросы миграции - какой файл, какой по счёту запрос внутри файла, результат применения';
comment on column migration_apply.id is 'Уникальный идентификатор записи';
comment on column migration_apply.migration_file_id is 'Файл миграции (migration_file.id), к которому относится запрос';
comment on column migration_apply.request_index is 'Номер запроса внутри файла (порядковый, см. migration collect - комментарий у каждого запроса)';
comment on column migration_apply.request_text is 'Текст применённого запроса';
comment on column migration_apply.applied_dt is 'Дата и время применения';
comment on column migration_apply.status is 'Статус выполнения запроса, или текст ошибки';
`

// WriteMigrationTablesFile writes buildDir/migration_tables.sql: the three
// CREATE TABLE statements above, followed by an INSERT seeding
// migration_version with platformVersion - the platform version
// `sqlfab baseline dump` was run against (see BaselineDump's
// --platform-version flag / VERSION file convention).
func WriteMigrationTablesFile(buildDir, platformVersion string) error {
	var b strings.Builder
	b.WriteString(migrationTablesDDL)
	fmt.Fprintf(&b, "\ninsert into migration_version (version) values (%s);\n", quoteOracleString(platformVersion))
	return os.WriteFile(filepath.Join(buildDir, "migration_tables.sql"), []byte(b.String()), 0o644)
}
