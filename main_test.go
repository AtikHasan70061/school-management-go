package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func testApp(t *testing.T) *app {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := initSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := seedDemoData(db); err != nil {
		t.Fatal(err)
	}
	return &app{db: db, adminUser: "admin", adminPass: "test-admin-password"}
}

func requestJSON(t *testing.T, handler http.Handler, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var content bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&content).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, &content)
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func loginCookie(t *testing.T, handler http.Handler, body any) *http.Cookie {
	t.Helper()
	response := requestJSON(t, handler, http.MethodPost, "/api/login", body, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatal("login response did not set a session cookie")
	return nil
}

func TestStudentLoginAndProfilePersistence(t *testing.T) {
	server := testApp(t)
	handler := server.routes()
	cookie := loginCookie(t, handler, map[string]any{
		"role": "student", "class": 10, "section": "A", "roll": 1, "password": defaultStudentPW,
	})

	response := requestJSON(t, handler, http.MethodGet, "/api/students/me", nil, cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("profile status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var student Student
	if err := json.Unmarshal(response.Body.Bytes(), &student); err != nil {
		t.Fatal(err)
	}
	if student.ID != "C10A001" || student.Name == "" {
		t.Fatalf("unexpected seeded student: %+v", student)
	}

	update := map[string]any{"name": "Student One", "email": "student@example.test", "activities": []string{"Chess"}}
	response = requestJSON(t, handler, http.MethodPut, "/api/students/me", update, cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("profile update status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	response = requestJSON(t, handler, http.MethodGet, "/api/students/me", nil, cookie)
	if err := json.Unmarshal(response.Body.Bytes(), &student); err != nil {
		t.Fatal(err)
	}
	if student.Name != "Student One" || student.Email != "student@example.test" || len(student.Activities) != 1 {
		t.Fatalf("profile update was not persisted: %+v", student)
	}
}

func TestAdminOnlyWritesAndStudentPaymentOwnership(t *testing.T) {
	server := testApp(t)
	handler := server.routes()
	studentCookie := loginCookie(t, handler, map[string]any{
		"role": "student", "class": 1, "section": "A", "roll": 1, "password": defaultStudentPW,
	})
	response := requestJSON(t, handler, http.MethodPost, "/api/faculty", map[string]string{
		"name": "Unauthorized", "subject": "Science",
	}, studentCookie)
	if response.Code != http.StatusForbidden {
		t.Fatalf("student faculty-write status = %d, want %d", response.Code, http.StatusForbidden)
	}
	response = requestJSON(t, handler, http.MethodPost, "/api/payments", map[string]string{
		"type": "Monthly Fee", "status": "paid",
	}, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous payment status = %d, want %d", response.Code, http.StatusUnauthorized)
	}

	adminCookie := loginCookie(t, handler, map[string]string{
		"role": "admin", "username": "admin", "password": "test-admin-password",
	})
	response = requestJSON(t, handler, http.MethodPost, "/api/faculty", map[string]string{
		"name": "Authorized", "subject": "Science",
	}, adminCookie)
	if response.Code != http.StatusCreated {
		t.Fatalf("admin faculty-write status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}

	response = requestJSON(t, handler, http.MethodPost, "/api/payments", map[string]string{
		"type": "Monthly Fee", "status": "paid",
	}, studentCookie)
	if response.Code != http.StatusCreated {
		t.Fatalf("student payment status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	response = requestJSON(t, handler, http.MethodGet, "/api/payments", nil, studentCookie)
	var payments []Payment
	if err := json.Unmarshal(response.Body.Bytes(), &payments); err != nil {
		t.Fatal(err)
	}
	if len(payments) != 1 || payments[0].Amount != 500 {
		t.Fatalf("unexpected stored payments: %+v", payments)
	}
}

func TestAdminCanCreateStudentsAndSaveMarks(t *testing.T) {
	server := testApp(t)
	handler := server.routes()
	adminCookie := loginCookie(t, handler, map[string]string{
		"role": "admin", "username": "admin", "password": "test-admin-password",
	})

	student := map[string]any{
		"name": "New Student", "id": "C2B005", "class": 2, "section": "B", "roll": 5,
		"marks": map[string]any{"2025": map[string]any{"1": map[string]int{"Math": 0}}},
	}
	response := requestJSON(t, handler, http.MethodPost, "/api/students", student, adminCookie)
	if response.Code != http.StatusOK {
		t.Fatalf("student create status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	response = requestJSON(t, handler, http.MethodPut, "/api/students/2/B/5/marks", map[string]any{
		"year": 2024, "semester": 2, "marks": map[string]int{"Math": 95, "English": 88},
	}, adminCookie)
	if response.Code != http.StatusOK {
		t.Fatalf("marks update status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	response = requestJSON(t, handler, http.MethodGet, "/api/results?class=2&section=B&roll=5", nil, nil)
	var result struct {
		Student resultStudent `json:"student"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Student.Marks["2024"]["2"]["Math"] != 95 {
		t.Fatalf("saved result was not returned: %+v", result.Student.Marks)
	}

	response = requestJSON(t, handler, http.MethodPut, "/api/students/2/B/5/password", map[string]string{
		"newPassword": "87654321",
	}, adminCookie)
	if response.Code != http.StatusOK {
		t.Fatalf("admin password reset status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	loginCookie(t, handler, map[string]any{
		"role": "student", "class": 2, "section": "B", "roll": 5, "password": "87654321",
	})
}

func TestAdmissionApplicationReviewCreatesStudent(t *testing.T) {
	server := testApp(t)
	handler := server.routes()
	application := map[string]any{
		"studentName": "Applicant Student", "dob": "2015-04-12", "gender": "Female",
		"preferredClass": 4, "previousSchool": "River School", "parentName": "Guardian Name",
		"parentContact": "01700000000", "email": "guardian@example.test", "address": "Dhaka",
	}

	response := requestJSON(t, handler, http.MethodPost, "/api/admissions", application, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("admission submit status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	var submitted AdmissionApplication
	if err := json.Unmarshal(response.Body.Bytes(), &submitted); err != nil {
		t.Fatal(err)
	}
	if submitted.ID == "" || submitted.Status != "pending" {
		t.Fatalf("unexpected submitted application: %+v", submitted)
	}
	if response = requestJSON(t, handler, http.MethodGet, "/api/admissions", nil, nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous application list status = %d, want %d", response.Code, http.StatusUnauthorized)
	}

	adminCookie := loginCookie(t, handler, map[string]string{
		"role": "admin", "username": "admin", "password": "test-admin-password",
	})
	response = requestJSON(t, handler, http.MethodGet, "/api/admissions", nil, adminCookie)
	var applications []AdmissionApplication
	if err := json.Unmarshal(response.Body.Bytes(), &applications); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || len(applications) != 1 || applications[0].ID != submitted.ID {
		t.Fatalf("unexpected admin application list: status=%d applications=%+v", response.Code, applications)
	}

	if _, err := server.db.Exec("DELETE FROM students WHERE class = 4 AND section = 'A' AND roll = 1"); err != nil {
		t.Fatal(err)
	}
	response = requestJSON(t, handler, http.MethodPut, "/api/admissions/"+submitted.ID,
		map[string]string{"status": "approved"}, adminCookie)
	var approved AdmissionApplication
	if err := json.Unmarshal(response.Body.Bytes(), &approved); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || approved.Status != "approved" || approved.StudentID != "C4A001" ||
		approved.AssignedClass != 4 || approved.Section != "A" || approved.Roll != 1 {
		t.Fatalf("unexpected admission approval: status=%d application=%+v", response.Code, approved)
	}
	studentCookie := loginCookie(t, handler, map[string]any{
		"role": "student", "class": 4, "section": "A", "roll": 1, "password": defaultStudentPW,
	})
	response = requestJSON(t, handler, http.MethodGet, "/api/students/me", nil, studentCookie)
	var student Student
	if err := json.Unmarshal(response.Body.Bytes(), &student); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || student.Name != "Applicant Student" || student.DateOfBirth != "2015-04-12" ||
		student.ParentName != "Guardian Name" || student.ParentContact != "01700000000" {
		t.Fatalf("approved application details were not saved to student: status=%d student=%+v", response.Code, student)
	}

	response = requestJSON(t, handler, http.MethodPut, "/api/admissions/"+submitted.ID,
		map[string]string{"status": "approved"}, adminCookie)
	if response.Code != http.StatusConflict {
		t.Fatalf("repeat approval status = %d, want %d", response.Code, http.StatusConflict)
	}
}

func TestAdmissionRequiresFieldsAndCannotApproveFullClass(t *testing.T) {
	server := testApp(t)
	handler := server.routes()
	response := requestJSON(t, handler, http.MethodPost, "/api/admissions", map[string]any{
		"studentName": "Missing guardian", "dob": "2015-04-12", "gender": "Male", "preferredClass": 2,
	}, nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("incomplete application status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	response = requestJSON(t, handler, http.MethodPost, "/api/admissions", map[string]any{
		"studentName": "Full Class Applicant", "dob": "2015-04-12", "gender": "Male", "preferredClass": 2,
		"parentName": "Guardian", "parentContact": "01700000000", "address": "Dhaka",
	}, nil)
	var submitted AdmissionApplication
	if err := json.Unmarshal(response.Body.Bytes(), &submitted); err != nil {
		t.Fatal(err)
	}
	adminCookie := loginCookie(t, handler, map[string]string{
		"role": "admin", "username": "admin", "password": "test-admin-password",
	})
	response = requestJSON(t, handler, http.MethodPut, "/api/admissions/"+submitted.ID,
		map[string]string{"status": "approved"}, adminCookie)
	if response.Code != http.StatusConflict {
		t.Fatalf("full-class approval status = %d, want %d: %s", response.Code, http.StatusConflict, response.Body.String())
	}
	response = requestJSON(t, handler, http.MethodGet, "/api/admissions", nil, adminCookie)
	var applications []AdmissionApplication
	if err := json.Unmarshal(response.Body.Bytes(), &applications); err != nil {
		t.Fatal(err)
	}
	if len(applications) != 1 || applications[0].Status != "pending" {
		t.Fatalf("full class should leave application pending: %+v", applications)
	}
	response = requestJSON(t, handler, http.MethodPut, "/api/admissions/"+submitted.ID,
		map[string]string{"status": "rejected"}, adminCookie)
	if response.Code != http.StatusOK {
		t.Fatalf("reject application status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
}

func TestStudentCanChangeOwnPassword(t *testing.T) {
	server := testApp(t)
	handler := server.routes()
	cookie := loginCookie(t, handler, map[string]any{
		"role": "student", "class": 3, "section": "C", "roll": 7, "password": defaultStudentPW,
	})
	response := requestJSON(t, handler, http.MethodPut, "/api/students/me/password", map[string]string{
		"currentPassword": defaultStudentPW, "newPassword": "12345678",
	}, cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("password change status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	loginCookie(t, handler, map[string]any{
		"role": "student", "class": 3, "section": "C", "roll": 7, "password": "12345678",
	})
}

func TestResultsAreReturnedWithoutPrivateStudentFields(t *testing.T) {
	server := testApp(t)
	handler := server.routes()
	homeResponse := httptest.NewRecorder()
	handler.ServeHTTP(homeResponse, httptest.NewRequest(http.MethodGet, "/", nil))
	if homeResponse.Code != http.StatusOK || !strings.Contains(homeResponse.Body.String(), "Green Vallby High School") {
		t.Fatalf("homepage response status = %d, want %d", homeResponse.Code, http.StatusOK)
	}

	response := requestJSON(t, handler, http.MethodGet, "/api/students", nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("student list status = %d, want %d", response.Code, http.StatusOK)
	}
	var students []Student
	if err := json.Unmarshal(response.Body.Bytes(), &students); err != nil {
		t.Fatal(err)
	}
	if len(students) != 1500 {
		t.Fatalf("student count = %d, want 1500", len(students))
	}
	if students[0].Contact != "" || students[0].Address != "" || students[0].Marks != nil {
		t.Fatalf("public student list included private fields: %+v", students[0])
	}

	response = requestJSON(t, handler, http.MethodGet, "/api/results?class=1&section=A&roll=1", nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("result status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var result struct {
		Student       resultStudent `json:"student"`
		TotalStudents int           `json:"totalStudents"`
		TopStudent    resultStudent `json:"topStudent"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Student.Roll != 1 || result.TotalStudents != 50 || result.TopStudent.Name == "" {
		t.Fatalf("unexpected result response: %+v", result)
	}
}
