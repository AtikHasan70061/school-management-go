# Go backend

The site now uses a Go server and SQLite for student accounts, profiles, results,
faculty entries, sessions, and demo payment records. Start the website through
the server rather than opening an HTML file directly:

```powershell
$env:ADMIN_USERNAME = "admin"
$env:ADMIN_PASSWORD = "choose-a-private-password"
go run .
```

Open `http://127.0.0.1:8080`. The first run creates `.data/school.db` and 1,500
sample student accounts. Sample student passwords are `12345`; change them
after signing in. Run the server from the repository folder and open the URL it
prints; do not open the HTML files directly or use a separate Live Server port,
because login and student search require the Go API on the same origin.
If port 8080 is already in use, set `ADDR` to another port before running and
open the URL printed by the server.

Prospective students can submit an application from the **Apply for Admission**
link on the homepage. Admission applications are stored in SQLite and reviewed
from the Admission Controller page. Approving an application creates a student
account in the requested class, assigns the first available roll in sections
A-C (up to 50 students per section), and sets the temporary student password to
`12345`. If every seat in that class is occupied, the application stays pending
until an administrator can make a seat available. Applicants should save the
application number shown after submission and wait for the school to contact
them; submission alone does not confirm admission.

The Admin, Admission Controller, and Exam Controller pages all use the same
server credentials. The username defaults to `admin`; if `ADMIN_PASSWORD` is
unset, the local development password is `12345`. Set `ADMIN_PASSWORD` before
deployment and do not expose the default credentials to a network. Old
browser-only controller passwords do not authenticate against the Go backend.

The old browser `localStorage` data is not automatically imported; it remains
in that browser but the Go pages no longer read it. The SQLite database starts
with the sample records above.

The sample admin username is `admin` for the Admin, Admission Controller, and
Exam Controller pages. Payment screens are a demo only; no real payment gateway
is connected.
