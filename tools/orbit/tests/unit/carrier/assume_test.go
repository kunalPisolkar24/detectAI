package carrier_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/aws-sdk-go-v2/service/sts/types"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

const aliceARN = "arn:aws:iam::123456789012:user/alice"
const wantSerial = "arn:aws:iam::123456789012:mfa/alice"

func testCarrierManifest() *manifest.Manifest {
	return &manifest.Manifest{
		Defaults: manifest.Defaults{
			Region:       "ap-southeast-2",
			SeederPolicy: []string{"state_bucket"},
		},
		Planes: map[string]manifest.PlaneConfig{
			"aws":   {},
			"floci": {Endpoint: "http://localhost:4566"},
		},
		Policies: map[string][]manifest.PolicyStatement{
			"state_bucket": {{Sid: "StateBucket", Actions: []string{"s3:ListBucket"}, Resources: []string{"arn:aws:s3:::detectai-${slug}-tfstate-${account}"}}},
		},
	}
}

func testAssumer(dir string, identity *fakeSTS, assume *fakeAssume) *carrier.Assumer {
	if identity.account == "" && identity.arn == "" && identity.err == nil {
		identity.account = "123456789012"
		identity.arn = aliceARN
	}
	assumer := &carrier.Assumer{
		Identity: identity,
		STS:      assume,
		IAM:      &fakeIAM{},
		Manifest: testCarrierManifest(),
		Cache:    carrier.Cache{Dir: dir},
	}
	if identity.err == nil && identity.account != "" && identity.arn != "" {
		// Establish the principal/account exactly as production flows do
		// (Check before Prepare); ignore the result for fixture setup.
		_, _, _, _ = assumer.Check(context.Background(), stacksWithRoles("chats"), "aws")
	}
	return assumer
}

func TestCheckNonAWS(t *testing.T) {
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, &fakeAssume{})
	for _, plane := range []string{"floci", "dev"} {
		account, serial, needsToken, err := assumer.Check(context.Background(), stacksWithRoles("chats"), plane)
		if err != nil {
			t.Fatal(err)
		}
		if account != "000000000000" || serial != "" || needsToken {
			t.Errorf("%s: account=%q serial=%q needsToken=%t", plane, account, serial, needsToken)
		}
	}
}

func TestCheckNeedsTokenWhenCacheMisses(t *testing.T) {
	identity := &fakeSTS{account: "123456789012", arn: aliceARN}
	assumer := testAssumer(t.TempDir(), identity, &fakeAssume{})
	account, serial, needsToken, err := assumer.Check(context.Background(), stacksWithRoles("chats", "users"), "aws")
	if err != nil {
		t.Fatal(err)
	}
	if account != "123456789012" || serial != wantSerial || !needsToken {
		t.Fatalf("account=%q serial=%q needsToken=%t", account, serial, needsToken)
	}
}

func TestCheckSkipsTokenWhenAllCached(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	for _, name := range []string{"chats", "users"} {
		arn := "arn:aws:iam::123456789012:role/detectai-" + name + "-seeder"
		if err := cache.Save(validSession(arn)); err != nil {
			t.Fatal(err)
		}
	}
	assumer := testAssumer(dir, &fakeSTS{account: "123456789012", arn: aliceARN}, &fakeAssume{})
	_, _, needsToken, err := assumer.Check(context.Background(), stacksWithRoles("chats", "users"), "aws")
	if err != nil {
		t.Fatal(err)
	}
	if needsToken {
		t.Error("cached roles should not require a token")
	}
}

func TestCheckIgnoresStacksWithoutSeederRole(t *testing.T) {
	assumer := testAssumer(t.TempDir(), &fakeSTS{account: "123456789012", arn: aliceARN}, &fakeAssume{})
	stacks := []manifest.Stack{{Name: "web", Slug: "web"}}
	_, _, needsToken, err := assumer.Check(context.Background(), stacks, "aws")
	if err != nil {
		t.Fatal(err)
	}
	if needsToken {
		t.Error("a stack with no seeder role should not need MFA")
	}
}

func TestCheckRejectsNonUserCaller(t *testing.T) {
	assumer := testAssumer(t.TempDir(), &fakeSTS{
		account: "123456789012",
		arn:     "arn:aws:sts::123456789012:assumed-role/developer/session",
	}, &fakeAssume{})
	_, _, _, err := assumer.Check(context.Background(), stacksWithRoles("chats"), "aws")
	if err == nil || !strings.Contains(err.Error(), "personal IAM user credentials") {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckPropagatesIdentityError(t *testing.T) {
	want := errors.New("access denied")
	assumer := testAssumer(t.TempDir(), &fakeSTS{err: want}, &fakeAssume{})
	_, _, _, err := assumer.Check(context.Background(), stacksWithRoles("chats"), "aws")
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestPrepareFansOutOneCodeAcrossRoles(t *testing.T) {
	assume := &fakeAssume{}
	assumer := testAssumer(t.TempDir(), &fakeSTS{account: "123456789012", arn: aliceARN}, assume)
	stacks := stacksWithRoles("chats", "users")

	if err := assumer.Prepare(context.Background(), stacks, "aws", "123456789012", wantSerial, "123456"); err != nil {
		t.Fatal(err)
	}
	if len(assume.calls) != 2 {
		t.Fatalf("assume calls = %d, want 2: %+v", len(assume.calls), assume.calls)
	}
	for _, call := range assume.calls {
		if call.serial != wantSerial || call.token != "123456" {
			t.Errorf("assume call = %+v", call)
		}
		if !strings.HasPrefix(call.roleName, "orbit-") {
			t.Errorf("role session name = %q", call.roleName)
		}
	}
}

func TestPrepareSkipsCachedRoles(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	if err := cache.Save(validSession("arn:aws:iam::123456789012:role/detectai-chats-seeder")); err != nil {
		t.Fatal(err)
	}
	assume := &fakeAssume{}
	assumer := testAssumer(dir, &fakeSTS{}, assume)

	if err := assumer.Prepare(context.Background(), stacksWithRoles("chats", "users"), "aws", "123456789012", wantSerial, "123456"); err != nil {
		t.Fatal(err)
	}
	if len(assume.calls) != 1 || !strings.Contains(assume.calls[0].arn, "users") {
		t.Errorf("assume calls = %+v, want only users", assume.calls)
	}
}

func TestPrepareSkipsTokenWhenSessionCached(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	if err := cache.Save(validSession("arn:aws:iam::123456789012:role/detectai-chats-seeder")); err != nil {
		t.Fatal(err)
	}
	assume := &fakeAssume{}
	assumer := testAssumer(dir, &fakeSTS{}, assume)
	if err := assumer.Prepare(context.Background(), stacksWithRoles("chats"), "aws", "123456789012", wantSerial, ""); err != nil {
		t.Fatalf("cached roles should not demand an MFA token: %v", err)
	}
	if len(assume.calls) != 0 {
		t.Errorf("assume should not run for cached roles: %+v", assume.calls)
	}
}

func TestRefreshReassumesCachedRole(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	arn := "arn:aws:iam::123456789012:role/detectai-chats-seeder"
	if err := cache.Save(validSession(arn)); err != nil {
		t.Fatal(err)
	}
	assume := &fakeAssume{}
	assumer := testAssumer(dir, &fakeSTS{}, assume)

	notes, err := assumer.Refresh(context.Background(), stacksWithRoles("chats"), "aws", "123456789012", wantSerial, "123456")
	if err != nil {
		t.Fatal(err)
	}
	if len(assume.calls) != 1 {
		t.Fatalf("assume calls = %+v, want one fresh assume after clear", assume.calls)
	}
	found := false
	for _, note := range notes {
		if strings.Contains(note, "refreshed session for detectai-chats-seeder") {
			found = true
		}
	}
	if !found {
		t.Errorf("notes = %v", notes)
	}
	if _, ok := cache.Load(arn); !ok {
		t.Error("refreshed session should be cached again")
	}
}

func TestDropSeederOnAWS(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	arn := "arn:aws:iam::123456789012:role/detectai-chats-seeder"
	if err := cache.Save(validSession(arn)); err != nil {
		t.Fatal(err)
	}
	iamClient := &fakeIAM{role: &iam.GetRoleOutput{Role: &iamtypes.Role{RoleName: aws.String("detectai-chats-seeder")}}}
	assumer := testAssumer(dir, &fakeSTS{}, &fakeAssume{})
	assumer.IAM = iamClient
	stack := stacksWithRoles("chats")[0]

	notes, err := assumer.DropSeeder(context.Background(), "aws", "123456789012", stack)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "dropped seeder role detectai-chats-seeder") {
		t.Fatalf("notes = %v", notes)
	}
	assertCalls(t, iamClient.calls, []string{"get-role", "delete-policy", "delete-role"})
	if _, ok := cache.Load(arn); ok {
		t.Error("cached session should be cleared when the role is dropped")
	}
}

func TestSeederStatusReportsCachedSession(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	arn := "arn:aws:iam::123456789012:role/detectai-chats-seeder"
	assumer := testAssumer(dir, &fakeSTS{}, &fakeAssume{})
	stack := stacksWithRoles("chats")[0]

	if role, cached := assumer.SeederStatus("aws", "123456789012", stack); role != "detectai-chats-seeder" || cached {
		t.Errorf("status before save = %q, %v, want role with no session", role, cached)
	}
	if err := cache.Save(validSession(arn)); err != nil {
		t.Fatal(err)
	}
	if role, cached := assumer.SeederStatus("aws", "123456789012", stack); role != "detectai-chats-seeder" || !cached {
		t.Errorf("status after save = %q, %v, want role with cached session", role, cached)
	}
	if role, cached := assumer.SeederStatus("floci", "000000000000", stack); role != "detectai-chats-seeder" || cached {
		t.Errorf("floci status = %q, %v, want role without a cached session", role, cached)
	}
}

func TestDropSeederFlociDeletesViaEmulatorIAM(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	arn := "arn:aws:iam::000000000000:role/detectai-chats-seeder"
	if err := cache.Save(validSession(arn)); err != nil {
		t.Fatal(err)
	}
	iamClient := &fakeIAM{role: &iam.GetRoleOutput{Role: &iamtypes.Role{RoleName: aws.String("detectai-chats-seeder")}}}
	assumer := testAssumer(dir, &fakeSTS{}, &fakeAssume{})
	assumer.IAMFor = func(string) carrier.IAMAPI { return iamClient }

	notes, err := assumer.DropSeeder(context.Background(), "floci", "000000000000", stacksWithRoles("chats")[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "dropped seeder role detectai-chats-seeder") {
		t.Fatalf("notes = %v", notes)
	}
	assertCalls(t, iamClient.calls, []string{"get-role", "delete-policy", "delete-role"})
	if _, ok := cache.Load(arn); ok {
		t.Error("cached session should be cleared when the role is dropped")
	}
}

func TestDropSeederAlreadyGone(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	arn := "arn:aws:iam::123456789012:role/detectai-chats-seeder"
	if err := cache.Save(validSession(arn)); err != nil {
		t.Fatal(err)
	}
	iamClient := &fakeIAM{}
	assumer := testAssumer(dir, &fakeSTS{}, &fakeAssume{})
	assumer.IAM = iamClient

	notes, err := assumer.DropSeeder(context.Background(), "aws", "123456789012", stacksWithRoles("chats")[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "seeder role detectai-chats-seeder already gone") {
		t.Fatalf("notes = %v", notes)
	}
	assertCalls(t, iamClient.calls, []string{"get-role"})
	if _, ok := cache.Load(arn); ok {
		t.Error("cached session should be cleared even when the role is already gone")
	}
}

func TestDropSeederRoleCheckErrorPropagates(t *testing.T) {
	dir := t.TempDir()
	iamClient := &fakeIAM{roleErr: errors.New("connection refused")}
	assumer := testAssumer(dir, &fakeSTS{}, &fakeAssume{})
	assumer.IAMFor = func(string) carrier.IAMAPI { return iamClient }

	notes, err := assumer.DropSeeder(context.Background(), "floci", "000000000000", stacksWithRoles("chats")[0])
	if err == nil || !strings.Contains(err.Error(), "check seeder role detectai-chats-seeder") {
		t.Fatalf("err = %v (notes %v), want role check error", err, notes)
	}
	assertCalls(t, iamClient.calls, []string{"get-role"})
}

func TestDropSeederDevIsNoop(t *testing.T) {
	iamClient := &fakeIAM{}
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, &fakeAssume{})
	assumer.IAM = iamClient

	notes, err := assumer.DropSeeder(context.Background(), "dev", "000000000000", stacksWithRoles("chats")[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "not dropped on plane") {
		t.Fatalf("notes = %v", notes)
	}
	if len(iamClient.calls) != 0 {
		t.Errorf("no IAM calls expected on dev: %v", iamClient.calls)
	}
}

func TestPrepareFlociConvergesAndAssumesWithoutMFA(t *testing.T) {
	dir := t.TempDir()
	assume := &fakeAssume{}
	iamClient := &fakeIAM{}
	m := loadPolicyCatalog(t, policyCatalog)
	assumer := &carrier.Assumer{
		Manifest: m,
		Cache:    carrier.Cache{Dir: dir},
		IAMFor:   func(string) carrier.IAMAPI { return iamClient },
		STSFor:   func(string) carrier.AssumeRoleAPI { return assume },
	}
	selected := []manifest.Stack{m.Stacks[0]}
	if err := assumer.Prepare(context.Background(), selected, "floci", "000000000000", "", ""); err != nil {
		t.Fatal(err)
	}
	if len(assume.calls) != 1 {
		t.Fatalf("assume calls = %+v, want one", assume.calls)
	}
	call := assume.calls[0]
	if call.arn != "arn:aws:iam::000000000000:role/detectai-svc-seeder" {
		t.Errorf("assumed arn = %q, want the emulator role arn", call.arn)
	}
	if call.serial != "" || call.token != "" {
		t.Errorf("floci assume should carry no MFA serial/token, got serial=%q token=%q", call.serial, call.token)
	}
	if len(iamClient.calls) == 0 || iamClient.calls[0] != "get-role" || iamClient.calls[len(iamClient.calls)-1] != "put-policy" {
		t.Errorf("IAM calls = %v, want converge before assume", iamClient.calls)
	}
	env, err := assumer.For(context.Background(), "floci", selected[0])
	if err != nil {
		t.Fatal(err)
	}
	if env["AWS_ACCESS_KEY_ID"] != "AKIAFAKE" {
		t.Errorf("floci env = %v, want the assumed session credentials", env)
	}
}

func TestPrepareSessionOnlyFlociSkipsDroppedRole(t *testing.T) {
	dir := t.TempDir()
	assume := &fakeAssume{}
	iamClient := &fakeIAM{}
	assumer := &carrier.Assumer{
		Manifest: testCarrierManifest(),
		Cache:    carrier.Cache{Dir: dir},
		IAMFor:   func(string) carrier.IAMAPI { return iamClient },
		STSFor:   func(string) carrier.AssumeRoleAPI { return assume },
	}
	stack := stacksWithRoles("chats")[0]

	if err := assumer.PrepareSessionOnly(context.Background(), []manifest.Stack{stack}, "floci", "000000000000", "", ""); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, iamClient.calls, []string{"get-role"})
	if len(assume.calls) != 0 {
		t.Errorf("dropped role should not be assumed: %+v", assume.calls)
	}
	if _, cached := assumer.SeederStatus("floci", "000000000000", stack); cached {
		t.Error("dropped role should report no cached session")
	}
	env, err := assumer.For(context.Background(), "floci", stack)
	if err != nil {
		t.Fatalf("floci status credentials should fall back to the emulator static credentials: %v", err)
	}
	if env["AWS_ACCESS_KEY_ID"] != "test" || env["AWS_SECRET_ACCESS_KEY"] != "test" {
		t.Errorf("floci env = %v, want static emulator credentials", env)
	}
}

func TestPrepareSessionOnlyFlociAssumesExistingRoleWithoutConverge(t *testing.T) {
	dir := t.TempDir()
	assume := &fakeAssume{}
	iamClient := &fakeIAM{role: &iam.GetRoleOutput{Role: &iamtypes.Role{RoleName: aws.String("detectai-chats-seeder")}}}
	assumer := &carrier.Assumer{
		Manifest: testCarrierManifest(),
		Cache:    carrier.Cache{Dir: dir},
		IAMFor:   func(string) carrier.IAMAPI { return iamClient },
		STSFor:   func(string) carrier.AssumeRoleAPI { return assume },
	}
	stack := stacksWithRoles("chats")[0]

	if err := assumer.PrepareSessionOnly(context.Background(), []manifest.Stack{stack}, "floci", "000000000000", "", ""); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, iamClient.calls, []string{"get-role"})
	if len(assume.calls) != 1 {
		t.Fatalf("existing role should be assumed once: %+v", assume.calls)
	}
	arn := "arn:aws:iam::000000000000:role/detectai-chats-seeder"
	if _, ok := (carrier.Cache{Dir: dir}).Load(arn); !ok {
		t.Error("assumed session should be cached")
	}
}

func TestPrepareSessionOnlyAWSSkipsDroppedRoleWithoutToken(t *testing.T) {
	assume := &fakeAssume{}
	iamClient := &fakeIAM{}
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, assume)
	assumer.IAM = iamClient

	if err := assumer.PrepareSessionOnly(context.Background(), stacksWithRoles("chats"), "aws", "123456789012", wantSerial, ""); err != nil {
		t.Fatalf("dropped role should not demand a token: %v", err)
	}
	assertCalls(t, iamClient.calls, []string{"get-role"})
	if len(assume.calls) != 0 {
		t.Errorf("dropped role should not be assumed: %+v", assume.calls)
	}
}

func TestPrepareSessionOnlyAWSAssumesExistingRoleWithoutConverge(t *testing.T) {
	assume := &fakeAssume{}
	iamClient := &fakeIAM{role: &iam.GetRoleOutput{Role: &iamtypes.Role{RoleName: aws.String("detectai-chats-seeder")}}}
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, assume)
	assumer.IAM = iamClient

	if err := assumer.PrepareSessionOnly(context.Background(), stacksWithRoles("chats"), "aws", "123456789012", wantSerial, "123456"); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, iamClient.calls, []string{"get-role"})
	if len(assume.calls) != 1 || assume.calls[0].token != "123456" || assume.calls[0].serial != wantSerial {
		t.Errorf("assume calls = %+v, want one call with the MFA serial/token", assume.calls)
	}
}

func TestPrepareRejectsInvalidCode(t *testing.T) {
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, &fakeAssume{})
	err := assumer.Prepare(context.Background(), stacksWithRoles("chats"), "aws", "123456789012", wantSerial, "123")
	if err == nil || !strings.Contains(err.Error(), "6-digit") {
		t.Fatalf("err = %v", err)
	}
}

func TestPreparePropagatesAssumeError(t *testing.T) {
	assume := &fakeAssume{err: errAssumeFailed}
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, assume)
	err := assumer.Prepare(context.Background(), stacksWithRoles("chats"), "aws", "123456789012", wantSerial, "123456")
	if !errors.Is(err, errAssumeFailed) {
		t.Fatalf("err = %v, want %v", err, errAssumeFailed)
	}
}

func TestPrepareRejectsIncompleteCredentials(t *testing.T) {
	expiry := time.Now().UTC().Add(12 * time.Hour)
	assume := &fakeAssume{creds: &types.Credentials{
		AccessKeyId:     strptr("AKIAFAKE"),
		SecretAccessKey: strptr("secret"),
		Expiration:      &expiry,
	}}
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, assume)
	err := assumer.Prepare(context.Background(), stacksWithRoles("chats"), "aws", "123456789012", wantSerial, "123456")
	if err == nil || !strings.Contains(err.Error(), "incomplete credential triplet") {
		t.Fatalf("err = %v", err)
	}
}

func TestPrepareNonAWSIsNoOp(t *testing.T) {
	assume := &fakeAssume{}
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, assume)
	if err := assumer.Prepare(context.Background(), stacksWithRoles("chats"), "dev", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if len(assume.calls) != 0 {
		t.Errorf("assume calls = %+v, want none", assume.calls)
	}
}

func TestPrepareConvergesBeforeAssume(t *testing.T) {
	dir := t.TempDir()
	assume := &fakeAssume{}
	iamClient := &fakeIAM{}
	m := loadPolicyCatalog(t, policyCatalog)
	assumer := &carrier.Assumer{
		Identity: &fakeSTS{account: "123456789012", arn: aliceARN},
		STS:      assume,
		IAM:      iamClient,
		Manifest: m,
		Cache:    carrier.Cache{Dir: dir},
	}
	selected := []manifest.Stack{m.Stacks[0]}
	if _, _, _, err := assumer.Check(context.Background(), selected, "aws"); err != nil {
		t.Fatal(err)
	}
	if err := assumer.Prepare(context.Background(), selected, "aws", "123456789012", wantSerial, "123456"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(iamClient.putPolicy, "arn:aws:sqs:ap-southeast-2:123456789012:events.fifo") {
		t.Errorf("policy = %q", iamClient.putPolicy)
	}
	if len(assume.calls) != 1 {
		t.Errorf("assume calls = %+v", assume.calls)
	}
	if iamClient.calls[0] != "get-role" || iamClient.calls[len(iamClient.calls)-1] != "put-policy" {
		t.Errorf("IAM calls = %v", iamClient.calls)
	}
}

func TestPrepareWarmCacheSkipsConvergeAndAssume(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	arn := "arn:aws:iam::123456789012:role/detectai-svc-seeder"
	if err := cache.Save(validSession(arn)); err != nil {
		t.Fatal(err)
	}
	assume := &fakeAssume{}
	iamClient := &fakeIAM{}
	m := loadPolicyCatalog(t, policyCatalog)
	assumer := &carrier.Assumer{
		Identity: &fakeSTS{account: "123456789012", arn: aliceARN},
		STS:      assume,
		IAM:      iamClient,
		Manifest: m,
		Cache:    cache,
	}
	if _, _, _, err := assumer.Check(context.Background(), stacksWithRoles("svc"), "aws"); err != nil {
		t.Fatal(err)
	}
	if err := assumer.Prepare(context.Background(), stacksWithRoles("svc"), "aws", "123456789012", wantSerial, "123456"); err != nil {
		t.Fatal(err)
	}
	if len(assume.calls) != 0 {
		t.Errorf("cached role should not be assumed: %+v", assume.calls)
	}
	if len(iamClient.calls) != 0 {
		t.Errorf("warm cache must skip trust convergence entirely (no session-ARN trust anchoring): %v", iamClient.calls)
	}
}

func TestPreparePropagatesConvergeError(t *testing.T) {
	iamClient := &fakeIAM{createErr: errAssumeFailed}
	m := loadPolicyCatalog(t, policyCatalog)
	assumer := &carrier.Assumer{
		Identity: &fakeSTS{account: "123456789012", arn: aliceARN},
		STS:      &fakeAssume{},
		IAM:      iamClient,
		Manifest: m,
		Cache:    carrier.Cache{Dir: t.TempDir()},
	}
	if _, _, _, err := assumer.Check(context.Background(), stacksWithRoles("svc"), "aws"); err != nil {
		t.Fatal(err)
	}
	err := assumer.Prepare(context.Background(), stacksWithRoles("svc"), "aws", "123456789012", wantSerial, "123456")
	if !errors.Is(err, errAssumeFailed) {
		t.Fatalf("err = %v, want %v", err, errAssumeFailed)
	}
}

func TestForReturnsCachedCredentials(t *testing.T) {
	dir := t.TempDir()
	cache := carrier.Cache{Dir: dir}
	arn := "arn:aws:iam::123456789012:role/detectai-chats-seeder"
	if err := cache.Save(validSession(arn)); err != nil {
		t.Fatal(err)
	}
	assumer := testAssumer(dir, &fakeSTS{account: "123456789012", arn: aliceARN}, &fakeAssume{})
	assumer.Check(context.Background(), stacksWithRoles("chats"), "aws")

	creds, err := assumer.For(context.Background(), "aws", manifest.Stack{Name: "chats", SeederRole: "detectai-chats-seeder"})
	if err != nil {
		t.Fatal(err)
	}
	if creds["AWS_ACCESS_KEY_ID"] != "AKIAFAKE" || creds["AWS_SESSION_TOKEN"] != "token" {
		t.Errorf("credentials = %v", creds)
	}
}

func TestForFlociFallsBackToEmulatorCredentials(t *testing.T) {
	assumer := testAssumer(t.TempDir(), &fakeSTS{}, &fakeAssume{})
	stack := manifest.Stack{Name: "chats", SeederRole: "detectai-chats-seeder"}

	creds, err := assumer.For(context.Background(), "floci", stack)
	if err != nil {
		t.Fatalf("floci without a cached session should use emulator credentials: %v", err)
	}
	if creds["AWS_ACCESS_KEY_ID"] != "test" || creds["AWS_SECRET_ACCESS_KEY"] != "test" {
		t.Errorf("floci credentials without a session = %v, want static emulator credentials", creds)
	}

	creds, err = assumer.For(context.Background(), "floci", manifest.Stack{Name: "web"})
	if err != nil {
		t.Fatal(err)
	}
	if creds["AWS_ACCESS_KEY_ID"] != "test" || creds["AWS_SECRET_ACCESS_KEY"] != "test" {
		t.Errorf("floci credentials for a roleless stack = %v", creds)
	}

	creds, err = assumer.For(context.Background(), "dev", stack)
	if err != nil {
		t.Fatal(err)
	}
	if creds != nil {
		t.Errorf("dev credentials = %v, want ambient", creds)
	}
	creds, err = assumer.For(context.Background(), "aws", manifest.Stack{Name: "web"})
	if err != nil {
		t.Fatal(err)
	}
	if creds != nil {
		t.Errorf("stack without seeder role = %v, want ambient", creds)
	}
}

func TestForFailsWithoutSession(t *testing.T) {
	assumer := testAssumer(t.TempDir(), &fakeSTS{account: "123456789012", arn: aliceARN}, &fakeAssume{})
	assumer.Check(context.Background(), stacksWithRoles("chats"), "aws")
	_, err := assumer.For(context.Background(), "aws", manifest.Stack{Name: "chats", SeederRole: "detectai-chats-seeder"})
	if err == nil || !strings.Contains(err.Error(), "no valid session") {
		t.Fatalf("err = %v", err)
	}
}
