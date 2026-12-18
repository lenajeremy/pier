# Sourced in the e2e suite after Postgres. Uses only its temporary Pier instance.
step "give a small project SQLite, and production and previews a file each"
curl -fsS -b "$JAR" -H 'X-Pier: 1' -d '{"name":"diary"}' "$API/api/projects" >/dev/null
"$PIER" db create --sqlite diary | grep -q 'diary has SQLite' || fail "pier db create --sqlite"
mkdir -p "$WORK/diary" && cd "$WORK/diary"
# A user of the image's own has to be able to write the file, and to read
# the code Pier unpacked.
cat >Dockerfile <<'DOCKER'
FROM node:22-alpine
WORKDIR /app
COPY server.js .
USER 4321
EXPOSE 3210
CMD ["node","server.js"]
DOCKER
cat >server.js <<'JS'
const { DatabaseSync } = require('node:sqlite')
const db = new DatabaseSync(process.env.DATABASE_PATH)
db.exec('PRAGMA busy_timeout = 5000; CREATE TABLE IF NOT EXISTS days (id INTEGER PRIMARY KEY)')
require('node:http').createServer((req, res) => {
  if (req.url === '/write') db.exec('INSERT INTO days DEFAULT VALUES')
  res.end(`${db.prepare('SELECT count(*) AS n FROM days').get().n} in ${process.env.DATABASE_URL} of ${require('node:fs').readdirSync('/data')}`)
}).listen(Number(process.env.PORT), '0.0.0.0')
JS
"$PIER" deploy --project diary --prod > "$WORK/diary-prod.log" || { cat "$WORK/diary-prod.log"; fail "the SQLite app didn't deploy"; }
grep -q "with the project's SQLite as DATABASE_URL, DATABASE_PATH" "$WORK/diary-prod.log" || fail "the build log doesn't say it has the database"
fetch diary.$DOMAIN /write >/dev/null
[[ $(fetch diary.$DOMAIN /write) == "2 in file:/data/production/data.db of production" ]] || fail "production didn't write to its file alone"
"$PIER" deploy > "$WORK/diary-preview.log" || { cat "$WORK/diary-preview.log"; fail "the SQLite preview didn't deploy"; }
DP=$(sed -n 's|.*alias   http://\(diary-[0-9a-f]*\.[a-z.]*\):.*|\1|p' "$WORK/diary-preview.log" | tail -1)
[[ $(fetch "$DP" /) == "0 in file:/data/preview/data.db of preview" ]] || fail "the preview didn't get a file of its own"

step "keep SQLite's data across a deploy, query it, copy it, and restore it"
"$PIER" deploy --prod > "$WORK/diary-again.log" || { cat "$WORK/diary-again.log"; fail "the second deploy failed"; }
[[ $(fetch diary.$DOMAIN /) == "2 in "* ]] || fail "a deploy lost the data"
[[ $("$PIER" db query "SELECT count(*) AS n FROM days" diary | tail -1) == 2 ]] || fail "pier db query"
"$PIER" db query "ATTACH '$DATA/pier.db' AS pier" diary >/dev/null 2>&1 && fail "a query opened Pier's own database"
"$PIER" db pull diary --output "$WORK/diary.db" >/dev/null || fail "pier db pull"
[[ $(head -c 15 "$WORK/diary.db") == "SQLite format 3" ]] || fail "pier db pull didn't save a database"
"$PIER" db backup diary >/dev/null || fail "backing up SQLite"
saved=$("$PIER" db backups diary | awk '$2=="production"{print $1; exit}')
"$PIER" db query "DELETE FROM days" diary 2>/dev/null
curl -fsS -b "$JAR" -H 'X-Pier: 1' -X POST "$API/api/projects/diary/database/backups/$saved/restore" >/dev/null || fail "restoring SQLite"
[[ $(fetch diary.$DOMAIN /) == "2 in "* ]] || fail "the running app doesn't see the restored data"
"$PIER" db tunnel diary --port 15498 >/dev/null 2>&1 && fail "a tunnel opened to a file"
cd "$WORK"
curl -fsS -b "$JAR" -H 'X-Pier: 1' -X DELETE "$API/api/projects/diary" >/dev/null || fail "couldn't delete the project"
[[ ! -e $DATA/sqlite/diary ]] || fail "the deleted project's files are still there"
ls "$DATA/backups/deleted"/diary-*/ | grep -q '^last-production.db.gz$' || fail "the deleted project's last SQLite backup wasn't kept"
echo "SQLite served production and previews, and went with its project"
