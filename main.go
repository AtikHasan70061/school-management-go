package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	mathrand "math/rand"
	"net/mail"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

const (
	sessionCookieName    = "green_valley_session"
	sessionDuration      = 24 * time.Hour
	defaultStudentPW     = "12345"
	defaultAdminPassword = "12345"
)

type app struct {
	db        *sql.DB
	adminUser string
	adminPass string
}

type Student struct {
	ID              string                               `json:"id"`
	Name            string                               `json:"name"`
	Class           int                                  `json:"class"`
	Section         string                               `json:"section"`
	Roll            int                                  `json:"roll"`
	Marks           map[string]map[string]map[string]int `json:"marks"`
	PresentDays     int                                  `json:"presentDays"`
	Image           string                               `json:"img,omitempty"`
	BloodGroup      string                               `json:"bloodGroup,omitempty"`
	Contact         string                               `json:"contact,omitempty"`
	Address         string                               `json:"address,omitempty"`
	ParentName      string                               `json:"parentName,omitempty"`
	ParentContact   string                               `json:"parentContact,omitempty"`
	Email           string                               `json:"email,omitempty"`
	GuardianContact string                               `json:"guardianContact,omitempty"`
	City            string                               `json:"city,omitempty"`
	PostalCode      string                               `json:"postalCode,omitempty"`
	SectionTeacher  string                               `json:"sectionTeacher,omitempty"`
	House           string                               `json:"house,omitempty"`
	DateOfBirth     string                               `json:"dob,omitempty"`
	Activities      []string                             `json:"activities,omitempty"`
	Photo           string                               `json:"photo,omitempty"`
}

type Faculty struct {
	ID             int64  `json:"id,omitempty"`
	Name           string `json:"name"`
	Subject        string `json:"subject"`
	SSCSchool      string `json:"sscSchool"`
	HSCCollege     string `json:"hscCollege"`
	HonoursSubject string `json:"honoursSubject"`
	MastersSubject string `json:"mastersSubject"`
	University     string `json:"university"`
	BloodGroup     string `json:"bloodGroup"`
	Contact        string `json:"contact"`
	Location       string `json:"location"`
	Experience     string `json:"experience"`
	Project        string `json:"project"`
	Image          string `json:"img"`
}

type Payment struct {
	ID        string `json:"id"`
	StudentID string `json:"studentId,omitempty"`
	Type      string `json:"type"`
	Amount    int    `json:"amount"`
	Notes     string `json:"notes,omitempty"`
	Date      string `json:"date"`
	Status    string `json:"status"`
	Method    string `json:"method"`
}

type AdmissionApplication struct {
	ID             string `json:"id"`
	StudentName    string `json:"studentName"`
	DateOfBirth    string `json:"dob"`
	Gender         string `json:"gender"`
	PreferredClass int    `json:"preferredClass"`
	PreviousSchool string `json:"previousSchool,omitempty"`
	ParentName     string `json:"parentName"`
	ParentContact  string `json:"parentContact"`
	Email          string `json:"email,omitempty"`
	Address        string `json:"address"`
	Status         string `json:"status"`
	SubmittedAt    string `json:"submittedAt"`
	StudentID      string `json:"studentId,omitempty"`
	AssignedClass  int    `json:"assignedClass,omitempty"`
	Section        string `json:"section,omitempty"`
	Roll           int    `json:"roll,omitempty"`
}

type session struct {
	Role    string
	Class   int
	Section string
	Roll    int
}

type apiError struct {
	Error string `json:"error"`
}

func main() {
	if err := os.MkdirAll(filepath.Join(".data"), 0700); err != nil {
		log.Fatal(err)
	}

	dbPath := filepath.Join(".data", "school.db")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if err := initSchema(db); err != nil {
		log.Fatal(err)
	}
	if err := seedDemoData(db); err != nil {
		log.Fatal(err)
	}

	adminUser := strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))
	if adminUser == "" {
		adminUser = "admin"
	}
	adminPass := os.Getenv("ADMIN_PASSWORD")
	if adminPass == "" {
		adminPass = defaultAdminPassword
		log.Printf("ADMIN_PASSWORD is unset. Using the local development default; set ADMIN_PASSWORD before deployment.")
	}

	server := &app{db: db, adminUser: adminUser, adminPass: adminPass}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("AHJ High school Go backend listening on http://%s", addr)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(httpServer.ListenAndServe())
}

func initSchema(db *sql.DB) error {
	const schema = `
CREATE TABLE IF NOT EXISTS students (
  class INTEGER NOT NULL,
  section TEXT NOT NULL,
  roll INTEGER NOT NULL,
  id TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  data_json TEXT NOT NULL,
  PRIMARY KEY (class, section, roll)
);
CREATE TABLE IF NOT EXISTS faculty (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  data_json TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS admission_applications (
  id TEXT PRIMARY KEY,
  student_name TEXT NOT NULL,
  date_of_birth TEXT NOT NULL,
  gender TEXT NOT NULL,
  preferred_class INTEGER NOT NULL,
  previous_school TEXT NOT NULL DEFAULT '',
  parent_name TEXT NOT NULL,
  parent_contact TEXT NOT NULL,
  email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL,
  status TEXT NOT NULL,
  submitted_at TEXT NOT NULL,
  student_id TEXT NOT NULL DEFAULT '',
  assigned_class INTEGER NOT NULL DEFAULT 0,
  section TEXT NOT NULL DEFAULT '',
  roll INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS payments (
  id TEXT PRIMARY KEY,
  student_class INTEGER NOT NULL,
  student_section TEXT NOT NULL,
  student_roll INTEGER NOT NULL,
  type TEXT NOT NULL,
  amount INTEGER NOT NULL,
  notes TEXT NOT NULL DEFAULT '',
  date TEXT NOT NULL,
  status TEXT NOT NULL,
  method TEXT NOT NULL,
  FOREIGN KEY (student_class, student_section, student_roll)
    REFERENCES students (class, section, roll) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  role TEXT NOT NULL,
  student_class INTEGER NOT NULL DEFAULT 0,
  student_section TEXT NOT NULL DEFAULT '',
  student_roll INTEGER NOT NULL DEFAULT 0,
  expires_at INTEGER NOT NULL
);
`
	_, err := db.Exec(schema)
	return err
}

func seedDemoData(db *sql.DB) error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM students").Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return nil
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(defaultStudentPW), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare("INSERT INTO students (class, section, roll, id, password_hash, data_json) VALUES (?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer stmt.Close()

	sections := []string{"A", "B", "C"}
	for class := 1; class <= 10; class++ {
		for _, section := range sections {
			for roll := 1; roll <= 50; roll++ {
				marks := make(map[string]int)
				for _, subject := range subjectsForClass(class) {
					marks[subject] = mathrand.Intn(41) + 60
				}
				student := Student{
					ID:          fmt.Sprintf("C%d%s%03d", class, section, roll),
					Name:        fmt.Sprintf("Student_%d%s%02d", class, section, roll),
					Class:       class,
					Section:     section,
					Roll:        roll,
					Marks:       map[string]map[string]map[string]int{"2025": {"1": marks}},
					PresentDays: mathrand.Intn(11) + 110,
					Activities:  []string{"No activities recorded"},
				}
				data, err := json.Marshal(student)
				if err != nil {
					return err
				}
				if _, err := stmt.Exec(class, section, roll, student.ID, string(passwordHash), string(data)); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/me", a.me)
	mux.HandleFunc("POST /api/admissions", a.submitAdmission)
	mux.HandleFunc("GET /api/admissions", a.listAdmissions)
	mux.HandleFunc("PUT /api/admissions/{id}", a.updateAdmission)
	mux.HandleFunc("GET /api/students", a.listStudents)
	mux.HandleFunc("POST /api/students", a.createStudent)
	mux.HandleFunc("GET /api/students/me", a.studentProfile)
	mux.HandleFunc("PUT /api/students/me", a.updateStudentProfile)
	mux.HandleFunc("PUT /api/students/me/password", a.changeStudentPassword)
	mux.HandleFunc("PUT /api/students/{class}/{section}/{roll}/marks", a.updateStudentMarks)
	mux.HandleFunc("PUT /api/students/{class}/{section}/{roll}/password", a.resetStudentPassword)
	mux.HandleFunc("GET /api/results", a.studentResult)
	mux.HandleFunc("GET /api/faculty", a.listFaculty)
	mux.HandleFunc("POST /api/faculty", a.createFaculty)
	mux.HandleFunc("GET /api/payments", a.listPayments)
	mux.HandleFunc("POST /api/payments", a.createPayment)
	mux.HandleFunc("DELETE /api/payments", a.clearPayments)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "API endpoint not found.")
	})
	mux.Handle("/", staticFiles(http.FileServer(http.Dir("."))))
	return mux
}

func (a *app) submitAdmission(w http.ResponseWriter, r *http.Request) {
	var application AdmissionApplication
	if !decodeJSON(w, r, &application) {
		return
	}
	application.StudentName = strings.TrimSpace(application.StudentName)
	application.DateOfBirth = strings.TrimSpace(application.DateOfBirth)
	application.Gender = strings.TrimSpace(application.Gender)
	application.PreviousSchool = strings.TrimSpace(application.PreviousSchool)
	application.ParentName = strings.TrimSpace(application.ParentName)
	application.ParentContact = strings.TrimSpace(application.ParentContact)
	application.Email = strings.TrimSpace(application.Email)
	application.Address = strings.TrimSpace(application.Address)
	if application.StudentName == "" || application.DateOfBirth == "" ||
		(application.Gender != "Male" && application.Gender != "Female" && application.Gender != "Other") ||
		application.PreferredClass < 1 || application.PreferredClass > 10 ||
		application.ParentName == "" || application.ParentContact == "" || application.Address == "" ||
		len(application.StudentName) > 120 || len(application.ParentName) > 120 ||
		len(application.ParentContact) > 32 || len(application.PreviousSchool) > 160 || len(application.Address) > 500 {
		writeError(w, http.StatusBadRequest, "Student name, date of birth, gender, valid class, guardian details and address are required.")
		return
	}
	dateOfBirth, err := time.Parse("2006-01-02", application.DateOfBirth)
	if err != nil || dateOfBirth.After(time.Now()) {
		writeError(w, http.StatusBadRequest, "Date of birth must be a valid date.")
		return
	}
	if application.Email != "" {
		address, err := mail.ParseAddress(application.Email)
		if err != nil || address.Address != application.Email || len(application.Email) > 254 {
			writeError(w, http.StatusBadRequest, "Enter a valid email address.")
			return
		}
	}
	id, err := randomToken(9)
	if err != nil {
		serverError(w, err)
		return
	}
	application.ID = "ADM-" + strings.ToUpper(id)
	application.Status = "pending"
	application.SubmittedAt = time.Now().UTC().Format(time.RFC3339)
	_, err = a.db.Exec(`INSERT INTO admission_applications
(id, student_name, date_of_birth, gender, preferred_class, previous_school, parent_name, parent_contact, email, address, status, submitted_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		application.ID, application.StudentName, application.DateOfBirth, application.Gender,
		application.PreferredClass, application.PreviousSchool, application.ParentName,
		application.ParentContact, application.Email, application.Address, application.Status, application.SubmittedAt)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, application)
}

func (a *app) listAdmissions(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	rows, err := a.db.Query(`SELECT id, student_name, date_of_birth, gender, preferred_class, previous_school,
parent_name, parent_contact, email, address, status, submitted_at, student_id, assigned_class, section, roll
FROM admission_applications ORDER BY submitted_at DESC`)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	applications := make([]AdmissionApplication, 0)
	for rows.Next() {
		var application AdmissionApplication
		if err := rows.Scan(&application.ID, &application.StudentName, &application.DateOfBirth,
			&application.Gender, &application.PreferredClass, &application.PreviousSchool,
			&application.ParentName, &application.ParentContact, &application.Email, &application.Address,
			&application.Status, &application.SubmittedAt, &application.StudentID,
			&application.AssignedClass, &application.Section, &application.Roll); err != nil {
			serverError(w, err)
			return
		}
		applications = append(applications, application)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, applications)
}

func (a *app) updateAdmission(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Status != "approved" && input.Status != "rejected" {
		writeError(w, http.StatusBadRequest, "Status must be approved or rejected.")
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()

	var application AdmissionApplication
	err = tx.QueryRow(`SELECT id, student_name, date_of_birth, gender, preferred_class, previous_school,
parent_name, parent_contact, email, address, status, submitted_at
FROM admission_applications WHERE id = ?`, r.PathValue("id")).Scan(
		&application.ID, &application.StudentName, &application.DateOfBirth, &application.Gender,
		&application.PreferredClass, &application.PreviousSchool, &application.ParentName,
		&application.ParentContact, &application.Email, &application.Address, &application.Status, &application.SubmittedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Admission application not found.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if application.Status != "pending" {
		writeError(w, http.StatusConflict, "This application has already been reviewed.")
		return
	}
	if input.Status == "rejected" {
		if _, err := tx.Exec("UPDATE admission_applications SET status = 'rejected' WHERE id = ?", application.ID); err != nil {
			serverError(w, err)
			return
		}
		application.Status = "rejected"
	} else {
		section, roll, err := findAvailableSeat(tx, application.PreferredClass)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusConflict, "No seats are available in the selected class.")
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(defaultStudentPW), bcrypt.DefaultCost)
		if err != nil {
			serverError(w, err)
			return
		}
		student := Student{
			ID: applicationStudentID(application.PreferredClass, section, roll), Name: application.StudentName,
			Class: application.PreferredClass, Section: section, Roll: roll,
			Marks: map[string]map[string]map[string]int{
				strconv.Itoa(time.Now().Year()): {"1": emptyMarks(application.PreferredClass)},
			},
			Image: "school.png", BloodGroup: "", Contact: application.ParentContact,
			Address: application.Address, ParentName: application.ParentName,
			ParentContact: application.ParentContact, Email: application.Email,
			DateOfBirth: application.DateOfBirth,
		}
		data, err := json.Marshal(student)
		if err != nil {
			serverError(w, err)
			return
		}
		if _, err := tx.Exec(`INSERT INTO students (class, section, roll, id, password_hash, data_json)
VALUES (?, ?, ?, ?, ?, ?)`, student.Class, student.Section, student.Roll, student.ID, string(passwordHash), string(data)); err != nil {
			serverError(w, err)
			return
		}
		if _, err := tx.Exec(`UPDATE admission_applications SET status = 'approved', student_id = ?,
assigned_class = ?, section = ?, roll = ? WHERE id = ?`,
			student.ID, student.Class, student.Section, student.Roll, application.ID); err != nil {
			serverError(w, err)
			return
		}
		application.Status = "approved"
		application.StudentID = student.ID
		application.AssignedClass = student.Class
		application.Section = student.Section
		application.Roll = student.Roll
	}
	if err := tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, application)
}

func findAvailableSeat(tx *sql.Tx, class int) (string, int, error) {
	for _, section := range []string{"A", "B", "C"} {
		for roll := 1; roll <= 50; roll++ {
			var exists int
			err := tx.QueryRow("SELECT 1 FROM students WHERE class = ? AND section = ? AND roll = ?", class, section, roll).Scan(&exists)
			if errors.Is(err, sql.ErrNoRows) {
				return section, roll, nil
			}
			if err != nil {
				return "", 0, err
			}
		}
	}
	return "", 0, sql.ErrNoRows
}

func applicationStudentID(class int, section string, roll int) string {
	return fmt.Sprintf("C%d%s%03d", class, section, roll)
}

func emptyMarks(class int) map[string]int {
	marks := make(map[string]int)
	for _, subject := range subjectsForClass(class) {
		marks[subject] = 0
	}
	return marks
}

func staticFiles(files http.Handler) http.Handler {
	allowed := map[string]bool{
		".html": true, ".css": true, ".js": true, ".png": true, ".jpg": true,
		".jpeg": true, ".avif": true, ".svg": true, ".ico": true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := filepath.ToSlash(filepath.Clean(r.URL.Path))
		if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/.data/") ||
			strings.HasPrefix(path, "/.git/") || path == "/main.go" ||
			path == "/go.mod" || path == "/go.sum" || path == "/.gitignore" {
			http.NotFound(w, r)
			return
		}
		if path == "/" {
			http.ServeFile(w, r, "index.html")
			return
		}
		if !allowed[strings.ToLower(filepath.Ext(path))] {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Role     string `json:"role"`
		Username string `json:"username"`
		Password string `json:"password"`
		Class    int    `json:"class"`
		Section  string `json:"section"`
		Roll     int    `json:"roll"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}

	var s session
	switch input.Role {
	case "admin":
		userOK := subtle.ConstantTimeCompare([]byte(input.Username), []byte(a.adminUser)) == 1
		passOK := subtle.ConstantTimeCompare([]byte(input.Password), []byte(a.adminPass)) == 1
		if !userOK || !passOK {
			writeError(w, http.StatusUnauthorized, "Invalid username or password.")
			return
		}
		s.Role = "admin"
	case "student":
		if input.Class < 1 || input.Class > 10 || !validSection(input.Section) || input.Roll < 1 || input.Roll > 50 || input.Password == "" {
			writeError(w, http.StatusBadRequest, "Class, section, roll and password are required.")
			return
		}
		var hash string
		err := a.db.QueryRow("SELECT password_hash FROM students WHERE class = ? AND section = ? AND roll = ?", input.Class, input.Section, input.Roll).Scan(&hash)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil) {
			writeError(w, http.StatusUnauthorized, "Invalid class, section, roll or password.")
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		s = session{Role: "student", Class: input.Class, Section: input.Section, Roll: input.Roll}
	default:
		writeError(w, http.StatusBadRequest, "Unsupported login role.")
		return
	}

	token, err := a.createSession(s)
	if err != nil {
		serverError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode,
		Expires: time.Now().Add(sessionDuration), MaxAge: int(sessionDuration.Seconds()),
	})
	if s.Role == "student" {
		student, err := a.findStudent(s.Class, s.Section, s.Roll)
		if err != nil {
			serverError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"role": s.Role, "student": student})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"role": s.Role})
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		hash := tokenHash(cookie.Value)
		if _, err := a.db.Exec("DELETE FROM sessions WHERE token_hash = ?", hash); err != nil {
			serverError(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Expires: time.Unix(0, 0), MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged out"})
}

func (a *app) me(w http.ResponseWriter, r *http.Request) {
	s, ok, err := a.sessionFor(r)
	if err != nil {
		serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please log in.")
		return
	}
	if s.Role == "student" {
		student, err := a.findStudent(s.Class, s.Section, s.Roll)
		if err != nil {
			serverError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"role": s.Role, "student": student})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"role": s.Role})
}

func (a *app) listStudents(w http.ResponseWriter, r *http.Request) {
	s, authenticated, err := a.sessionFor(r)
	if err != nil {
		serverError(w, err)
		return
	}
	rows, err := a.db.Query("SELECT data_json FROM students ORDER BY class, section, roll")
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	result := make([]Student, 0, 1500)
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			serverError(w, err)
			return
		}
		var student Student
		if err := json.Unmarshal([]byte(data), &student); err != nil {
			serverError(w, err)
			return
		}
		if !authenticated || s.Role != "admin" {
			student.BloodGroup = ""
			student.Contact = ""
			student.Address = ""
			student.ParentName = ""
			student.ParentContact = ""
			student.Email = ""
			student.GuardianContact = ""
			student.City = ""
			student.PostalCode = ""
			student.SectionTeacher = ""
			student.House = ""
			student.DateOfBirth = ""
			student.Activities = nil
			student.Photo = ""
			student.Marks = nil
		}
		result = append(result, student)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) createStudent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	var student Student
	if !decodeJSON(w, r, &student) {
		return
	}
	student.Name = strings.TrimSpace(student.Name)
	student.ID = strings.TrimSpace(student.ID)
	student.Section = strings.ToUpper(strings.TrimSpace(student.Section))
	if student.Name == "" || student.ID == "" || student.Class < 1 || student.Class > 10 ||
		!validSection(student.Section) || student.Roll < 1 || student.Roll > 50 {
		writeError(w, http.StatusBadRequest, "Name, ID, valid class, section and roll are required.")
		return
	}
	if student.Marks == nil {
		marks := make(map[string]int)
		for _, subject := range subjectsForClass(student.Class) {
			marks[subject] = 0
		}
		student.Marks = map[string]map[string]map[string]int{"2025": {"1": marks}}
	}
	data, err := json.Marshal(student)
	if err != nil {
		serverError(w, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(defaultStudentPW), bcrypt.DefaultCost)
	if err != nil {
		serverError(w, err)
		return
	}
	_, err = a.db.Exec(`
INSERT INTO students (class, section, roll, id, password_hash, data_json)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(class, section, roll) DO UPDATE SET id = excluded.id, data_json = excluded.data_json`,
		student.Class, student.Section, student.Roll, student.ID, string(hash), string(data))
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, student)
}

func (a *app) studentProfile(w http.ResponseWriter, r *http.Request) {
	s, ok := a.requireStudent(w, r)
	if !ok {
		return
	}
	student, err := a.findStudent(s.Class, s.Section, s.Roll)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, student)
}

func (a *app) updateStudentProfile(w http.ResponseWriter, r *http.Request) {
	s, ok := a.requireStudent(w, r)
	if !ok {
		return
	}
	var input struct {
		Name            string   `json:"name"`
		Email           string   `json:"email"`
		Contact         string   `json:"contact"`
		GuardianContact string   `json:"guardianContact"`
		Address         string   `json:"address"`
		City            string   `json:"city"`
		PostalCode      string   `json:"postalCode"`
		ParentName      string   `json:"parentName"`
		SectionTeacher  string   `json:"sectionTeacher"`
		House           string   `json:"house"`
		DateOfBirth     string   `json:"dob"`
		Activities      []string `json:"activities"`
		Photo           string   `json:"photo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	student, err := a.findStudent(s.Class, s.Section, s.Roll)
	if err != nil {
		serverError(w, err)
		return
	}
	student.Name = strings.TrimSpace(input.Name)
	if student.Name == "" {
		writeError(w, http.StatusBadRequest, "Name cannot be empty.")
		return
	}
	student.Email = strings.TrimSpace(input.Email)
	student.Contact = strings.TrimSpace(input.Contact)
	student.GuardianContact = strings.TrimSpace(input.GuardianContact)
	student.Address = strings.TrimSpace(input.Address)
	student.City = strings.TrimSpace(input.City)
	student.PostalCode = strings.TrimSpace(input.PostalCode)
	student.ParentName = strings.TrimSpace(input.ParentName)
	student.SectionTeacher = strings.TrimSpace(input.SectionTeacher)
	student.House = strings.TrimSpace(input.House)
	student.DateOfBirth = strings.TrimSpace(input.DateOfBirth)
	student.Activities = input.Activities
	student.Photo = input.Photo
	if err := a.saveStudent(student, ""); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, student)
}

func (a *app) changeStudentPassword(w http.ResponseWriter, r *http.Request) {
	s, ok := a.requireStudent(w, r)
	if !ok {
		return
	}
	var input struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if len(input.NewPassword) < 4 || len(input.NewPassword) > 72 {
		writeError(w, http.StatusBadRequest, "New password must be between 4 and 72 characters.")
		return
	}
	var oldHash string
	err := a.db.QueryRow("SELECT password_hash FROM students WHERE class = ? AND section = ? AND roll = ?", s.Class, s.Section, s.Roll).Scan(&oldHash)
	if err != nil {
		serverError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(oldHash), []byte(input.CurrentPassword)) != nil {
		writeError(w, http.StatusUnauthorized, "Current password is incorrect.")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		serverError(w, err)
		return
	}
	if _, err := a.db.Exec("UPDATE students SET password_hash = ? WHERE class = ? AND section = ? AND roll = ?", string(newHash), s.Class, s.Section, s.Roll); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password updated"})
}

func (a *app) updateStudentMarks(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	class, section, roll, ok := studentPath(w, r)
	if !ok {
		return
	}
	var input struct {
		Year     int            `json:"year"`
		Semester int            `json:"semester"`
		Marks    map[string]int `json:"marks"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Year < 2022 || input.Year > 2025 || input.Semester < 1 || input.Semester > 2 ||
		(input.Year == 2025 && input.Semester == 2) || len(input.Marks) == 0 {
		writeError(w, http.StatusBadRequest, "Invalid year, semester or marks.")
		return
	}
	for _, mark := range input.Marks {
		if mark < 0 || mark > 100 {
			writeError(w, http.StatusBadRequest, "Marks must be between 0 and 100.")
			return
		}
	}
	student, err := a.findStudent(class, section, roll)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Student not found.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if student.Marks == nil {
		student.Marks = make(map[string]map[string]map[string]int)
	}
	year := strconv.Itoa(input.Year)
	if student.Marks[year] == nil {
		student.Marks[year] = make(map[string]map[string]int)
	}
	student.Marks[year][strconv.Itoa(input.Semester)] = input.Marks
	if err := a.saveStudent(student, ""); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, student)
}

func (a *app) resetStudentPassword(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	class, section, roll, ok := studentPath(w, r)
	if !ok {
		return
	}
	var input struct {
		NewPassword string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if len(input.NewPassword) < 4 || len(input.NewPassword) > 72 {
		writeError(w, http.StatusBadRequest, "Password must be between 4 and 72 characters.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		serverError(w, err)
		return
	}
	result, err := a.db.Exec("UPDATE students SET password_hash = ? WHERE class = ? AND section = ? AND roll = ?", string(hash), class, section, roll)
	if err != nil {
		serverError(w, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		serverError(w, err)
		return
	}
	if count == 0 {
		writeError(w, http.StatusNotFound, "Student not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password reset"})
}

func (a *app) studentResult(w http.ResponseWriter, r *http.Request) {
	class, err := strconv.Atoi(r.URL.Query().Get("class"))
	if err != nil || class < 1 || class > 10 {
		writeError(w, http.StatusBadRequest, "A valid class is required.")
		return
	}
	section := strings.ToUpper(r.URL.Query().Get("section"))
	roll, err := strconv.Atoi(r.URL.Query().Get("roll"))
	if err != nil || !validSection(section) || roll < 1 || roll > 50 {
		writeError(w, http.StatusBadRequest, "A valid section and roll are required.")
		return
	}
	student, err := a.findStudent(class, section, roll)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Student not found.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	rows, err := a.db.Query("SELECT data_json FROM students WHERE class = ? AND section = ?", class, section)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	var classmates []resultStudent
	for rows.Next() {
		var data string
		var classmate Student
		if err := rows.Scan(&data); err != nil {
			serverError(w, err)
			return
		}
		if err := json.Unmarshal([]byte(data), &classmate); err != nil {
			serverError(w, err)
			return
		}
		classmates = append(classmates, resultStudentFrom(classmate))
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	top := classmates[0]
	for _, classmate := range classmates[1:] {
		if resultTotal(classmate.Marks) > resultTotal(top.Marks) {
			top = classmate
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"student": resultStudentFrom(student), "totalStudents": len(classmates), "topStudent": top,
	})
}

type resultStudent struct {
	ID          string                               `json:"id"`
	Name        string                               `json:"name"`
	Class       int                                  `json:"class"`
	Section     string                               `json:"section"`
	Roll        int                                  `json:"roll"`
	Marks       map[string]map[string]map[string]int `json:"marks"`
	PresentDays int                                  `json:"presentDays"`
}

func resultStudentFrom(student Student) resultStudent {
	return resultStudent{
		ID: student.ID, Name: student.Name, Class: student.Class, Section: student.Section,
		Roll: student.Roll, Marks: student.Marks, PresentDays: student.PresentDays,
	}
}

func resultTotal(marks map[string]map[string]map[string]int) int {
	total := 0
	for _, semesters := range marks {
		for _, subjects := range semesters {
			for _, mark := range subjects {
				total += mark
			}
		}
	}
	return total
}

func (a *app) listFaculty(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query("SELECT id, data_json FROM faculty ORDER BY id DESC")
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	result := make([]Faculty, 0)
	for rows.Next() {
		var faculty Faculty
		var data string
		if err := rows.Scan(&faculty.ID, &data); err != nil {
			serverError(w, err)
			return
		}
		if err := json.Unmarshal([]byte(data), &faculty); err != nil {
			serverError(w, err)
			return
		}
		result = append(result, faculty)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) createFaculty(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	var faculty Faculty
	if !decodeJSON(w, r, &faculty) {
		return
	}
	faculty.Name = strings.TrimSpace(faculty.Name)
	faculty.Subject = strings.TrimSpace(faculty.Subject)
	if faculty.Name == "" || faculty.Subject == "" {
		writeError(w, http.StatusBadRequest, "Faculty name and subject are required.")
		return
	}
	data, err := json.Marshal(faculty)
	if err != nil {
		serverError(w, err)
		return
	}
	result, err := a.db.Exec("INSERT INTO faculty (data_json) VALUES (?)", string(data))
	if err != nil {
		serverError(w, err)
		return
	}
	faculty.ID, err = result.LastInsertId()
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, faculty)
}

func (a *app) listPayments(w http.ResponseWriter, r *http.Request) {
	s, ok := a.requireStudent(w, r)
	if !ok {
		return
	}
	rows, err := a.db.Query(`
SELECT id, type, amount, notes, date, status, method
FROM payments WHERE student_class = ? AND student_section = ? AND student_roll = ?
ORDER BY date DESC`, s.Class, s.Section, s.Roll)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	result := make([]Payment, 0)
	for rows.Next() {
		var payment Payment
		if err := rows.Scan(&payment.ID, &payment.Type, &payment.Amount, &payment.Notes, &payment.Date, &payment.Status, &payment.Method); err != nil {
			serverError(w, err)
			return
		}
		result = append(result, payment)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) createPayment(w http.ResponseWriter, r *http.Request) {
	s, ok := a.requireStudent(w, r)
	if !ok {
		return
	}
	var input struct {
		Type   string `json:"type"`
		Notes  string `json:"notes"`
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	student, err := a.findStudent(s.Class, s.Section, s.Roll)
	if err != nil {
		serverError(w, err)
		return
	}
	amount, ok := feeAmount(student.Class, input.Type)
	if !ok {
		writeError(w, http.StatusBadRequest, "Unknown fee type.")
		return
	}
	if input.Status == "" {
		input.Status = "paid"
	}
	if input.Status != "paid" && input.Status != "draft" {
		writeError(w, http.StatusBadRequest, "Invalid payment status.")
		return
	}
	input.Notes = strings.TrimSpace(input.Notes)
	if len(input.Notes) > 500 {
		writeError(w, http.StatusBadRequest, "Notes cannot exceed 500 characters.")
		return
	}
	id, err := randomReceiptID()
	if err != nil {
		serverError(w, err)
		return
	}
	method := "Demo Local (no gateway)"
	if input.Status == "draft" {
		method = "Saved Draft"
	}
	payment := Payment{
		ID: id, StudentID: student.ID, Type: input.Type, Amount: amount, Notes: input.Notes,
		Date: time.Now().UTC().Format(time.RFC3339), Status: input.Status, Method: method,
	}
	_, err = a.db.Exec(`INSERT INTO payments
(id, student_class, student_section, student_roll, type, amount, notes, date, status, method)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		payment.ID, s.Class, s.Section, s.Roll, payment.Type, payment.Amount, payment.Notes,
		payment.Date, payment.Status, payment.Method)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, payment)
}

func (a *app) clearPayments(w http.ResponseWriter, r *http.Request) {
	s, ok := a.requireStudent(w, r)
	if !ok {
		return
	}
	if _, err := a.db.Exec("DELETE FROM payments WHERE student_class = ? AND student_section = ? AND student_roll = ?", s.Class, s.Section, s.Roll); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "payment history cleared"})
}

func (a *app) createSession(s session) (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	_, err = a.db.Exec(`INSERT INTO sessions
(token_hash, role, student_class, student_section, student_roll, expires_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		tokenHash(token), s.Role, s.Class, s.Section, s.Roll, time.Now().Add(sessionDuration).Unix())
	return token, err
}

func (a *app) sessionFor(r *http.Request) (session, bool, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if errors.Is(err, http.ErrNoCookie) {
		return session{}, false, nil
	}
	if err != nil {
		return session{}, false, err
	}
	var s session
	var expires int64
	err = a.db.QueryRow(`SELECT role, student_class, student_section, student_roll, expires_at
FROM sessions WHERE token_hash = ?`, tokenHash(cookie.Value)).Scan(&s.Role, &s.Class, &s.Section, &s.Roll, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return session{}, false, nil
	}
	if err != nil {
		return session{}, false, err
	}
	if expires <= time.Now().Unix() {
		_, deleteErr := a.db.Exec("DELETE FROM sessions WHERE token_hash = ?", tokenHash(cookie.Value))
		return session{}, false, deleteErr
	}
	return s, true, nil
}

func (a *app) requireAdmin(w http.ResponseWriter, r *http.Request) (session, bool) {
	s, ok, err := a.sessionFor(r)
	if err != nil {
		serverError(w, err)
		return session{}, false
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "Admin login required.")
		return session{}, false
	}
	if s.Role != "admin" {
		writeError(w, http.StatusForbidden, "Admin access required.")
		return session{}, false
	}
	return s, true
}

func (a *app) requireStudent(w http.ResponseWriter, r *http.Request) (session, bool) {
	s, ok, err := a.sessionFor(r)
	if err != nil {
		serverError(w, err)
		return session{}, false
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "Student login required.")
		return session{}, false
	}
	if s.Role != "student" {
		writeError(w, http.StatusForbidden, "Student account required.")
		return session{}, false
	}
	return s, true
}

func (a *app) findStudent(class int, section string, roll int) (Student, error) {
	var data string
	if err := a.db.QueryRow("SELECT data_json FROM students WHERE class = ? AND section = ? AND roll = ?", class, section, roll).Scan(&data); err != nil {
		return Student{}, err
	}
	var student Student
	if err := json.Unmarshal([]byte(data), &student); err != nil {
		return Student{}, err
	}
	return student, nil
}

func (a *app) saveStudent(student Student, passwordHash string) error {
	data, err := json.Marshal(student)
	if err != nil {
		return err
	}
	if passwordHash == "" {
		_, err = a.db.Exec("UPDATE students SET id = ?, data_json = ? WHERE class = ? AND section = ? AND roll = ?",
			student.ID, string(data), student.Class, student.Section, student.Roll)
		return err
	}
	_, err = a.db.Exec("UPDATE students SET id = ?, password_hash = ?, data_json = ? WHERE class = ? AND section = ? AND roll = ?",
		student.ID, passwordHash, string(data), student.Class, student.Section, student.Roll)
	return err
}

func studentPath(w http.ResponseWriter, r *http.Request) (int, string, int, bool) {
	class, err := strconv.Atoi(r.PathValue("class"))
	if err != nil || class < 1 || class > 10 {
		writeError(w, http.StatusBadRequest, "Invalid class.")
		return 0, "", 0, false
	}
	section := strings.ToUpper(r.PathValue("section"))
	if !validSection(section) {
		writeError(w, http.StatusBadRequest, "Invalid section.")
		return 0, "", 0, false
	}
	roll, err := strconv.Atoi(r.PathValue("roll"))
	if err != nil || roll < 1 || roll > 50 {
		writeError(w, http.StatusBadRequest, "Invalid roll.")
		return 0, "", 0, false
	}
	return class, section, roll, true
}

func subjectsForClass(class int) []string {
	if class <= 5 {
		return []string{"Math", "English", "Bangla", "Science", "ICT", "Arts", "Sports"}
	}
	return []string{"Math", "English", "Bangla", "Physics", "Chemistry", "Biology", "ICT", "History", "Geography", "Economics", "Arts", "Sports", "Religion", "Social Science"}
}

func validSection(section string) bool {
	return section == "A" || section == "B" || section == "C"
}

func feeAmount(class int, feeType string) (int, bool) {
	group := ""
	switch {
	case class >= 1 && class <= 3:
		group = "1-3"
	case class >= 4 && class <= 6:
		group = "4-6"
	case class >= 7 && class <= 8:
		group = "7-8"
	case class >= 9 && class <= 10:
		group = "9-10"
	default:
		return 0, false
	}
	matrix := map[string]map[string]int{
		"Monthly Fee":     {"1-3": 500, "4-6": 700, "7-8": 900, "9-10": 1200},
		"Exam Fee":        {"1-3": 300, "4-6": 400, "7-8": 500, "9-10": 600},
		"Transport Fee":   {"1-3": 200, "4-6": 250, "7-8": 300, "9-10": 400},
		"Library Fee":     {"1-3": 80, "4-6": 120, "7-8": 150, "9-10": 200},
		"Sports Fee":      {"1-3": 60, "4-6": 100, "7-8": 140, "9-10": 180},
		"Laboratory Fee":  {"1-3": 120, "4-6": 180, "7-8": 240, "9-10": 320},
		"Development Fee": {"1-3": 200, "4-6": 300, "7-8": 400, "9-10": 600},
	}
	amount, ok := matrix[feeType][group]
	return amount, ok
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request JSON: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "Request must contain one JSON object.")
		return false
	}
	return true
}

func randomToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func randomReceiptID() (string, error) {
	token, err := randomToken(7)
	if err != nil {
		return "", err
	}
	return "R" + strings.ToUpper(token), nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, apiError{Error: message})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("request failed: %v", err)
	writeError(w, http.StatusInternalServerError, "An internal server error occurred.")
}
