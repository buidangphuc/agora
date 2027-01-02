package evalv1_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/buidangphuc/agora/contracts/internal/baseline"
)

const (
	evalProto = "platform/eval/v1/eval.proto"
	evalPkg   = "platform.eval.v1"
	protoRel  = "contracts"
	card      = "repeated message:platform.eval.v1.Card"
)

func run(t *testing.T, dir string, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func repoRoot(t *testing.T) string {
	t.Helper()
	out, err := run(t, ".", "git", "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatalf("git toplevel: %v\n%s", err, out)
	}
	return strings.TrimSpace(out)
}

func baseInput(t *testing.T, root string) string {
	t.Helper()
	common, err := run(t, root, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		t.Fatalf("git common dir: %v\n%s", err, common)
	}
	ref := os.Getenv("EVAL_BASE_REF")
	if ref == "" {
		for _, c := range []string{"main", "origin/main", "feat/llm-eval-platform"} {
			if _, err := run(t, root, "git", "rev-parse", "--verify", "--quiet", c); err == nil {
				ref = c
				break
			}
		}
	}
	if ref == "" {
		t.Fatalf("no base ref found for buf breaking")
	}
	dir, err := baseline.Dir(ref)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(common) + "#ref=" + ref + ",subdir=" + dir
}

func evalFile(t *testing.T) protoreflect.FileDescriptor {
	t.Helper()
	if _, err := os.Stat(filepath.Join("..", "..", "..", filepath.FromSlash(evalProto))); err != nil {
		t.Fatalf("%s missing: %v", evalProto, err)
	}
	cmd := exec.Command("buf", "build", "-o", "-#format=binpb")
	cmd.Dir = "../../.."
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("buf build failed: %v\n%s", err, stderr.String())
	}
	var set descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(out.Bytes(), &set); err != nil {
		t.Fatalf("decode image: %v", err)
	}
	files, err := protodesc.NewFiles(&set)
	if err != nil {
		t.Fatalf("build files: %v", err)
	}
	fd, err := files.FindFileByPath(evalProto)
	if err != nil {
		t.Fatalf("find %s: %v", evalProto, err)
	}
	return fd
}

func src(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(evalProto)))
	if err != nil {
		t.Fatalf("read %s: %v", evalProto, err)
	}
	return string(b)
}

func kindOf(f protoreflect.FieldDescriptor) string {
	var k string
	switch f.Kind() {
	case protoreflect.MessageKind:
		k = "message:" + string(f.Message().FullName())
	case protoreflect.EnumKind:
		k = "enum:" + string(f.Enum().FullName())
	default:
		k = f.Kind().String()
	}
	if f.IsList() {
		return "repeated " + k
	}
	if f.HasOptionalKeyword() {
		return "optional " + k
	}
	return k
}

func shape(t *testing.T, fd protoreflect.FileDescriptor, msg string, want map[string]string) {
	t.Helper()
	md := fd.Messages().ByName(protoreflect.Name(msg))
	if md == nil {
		t.Errorf("message %s missing", msg)
		return
	}
	got := map[string]string{}
	for i := 0; i < md.Fields().Len(); i++ {
		f := md.Fields().Get(i)
		got[string(f.Name())] = kindOf(f)
	}
	for n, w := range want {
		g, ok := got[n]
		if !ok {
			t.Errorf("%s.%s missing (want %s)", msg, n, w)
			continue
		}
		if g != w {
			t.Errorf("%s.%s = %s, want %s", msg, n, g, w)
		}
	}
	for n, g := range got {
		if _, ok := want[n]; !ok {
			t.Errorf("%s has unexpected field %s (%s)", msg, n, g)
		}
	}
}

func fieldNames(t *testing.T, fd protoreflect.FileDescriptor, msg string) []string {
	t.Helper()
	md := fd.Messages().ByName(protoreflect.Name(msg))
	if md == nil {
		t.Fatalf("message %s missing", msg)
	}
	var names []string
	for i := 0; i < md.Fields().Len(); i++ {
		names = append(names, string(md.Fields().Get(i).Name()))
	}
	return names
}

func tokens(name string) []string { return strings.Split(name, "_") }

func noTokens(t *testing.T, fd protoreflect.FileDescriptor, msg string, forbidden ...string) {
	t.Helper()
	bad := map[string]bool{}
	for _, f := range forbidden {
		bad[f] = true
	}
	for _, n := range fieldNames(t, fd, msg) {
		for _, tok := range tokens(n) {
			if bad[tok] {
				t.Errorf("%s.%s has forbidden token %q", msg, n, tok)
			}
		}
	}
}

func commentBefore(lines []string, i int) string {
	var block []string
	for j := i - 1; j >= 0; j-- {
		c := strings.TrimSpace(lines[j])
		if !strings.HasPrefix(c, "//") {
			break
		}
		block = append([]string{strings.TrimPrefix(c, "//")}, block...)
	}
	return strings.Join(block, "\n")
}

func trailing(line string) string {
	if i := strings.Index(line, "//"); i >= 0 {
		return line[i+2:]
	}
	return ""
}

func declDoc(t *testing.T, s, kind, name string) string {
	t.Helper()
	lines := strings.Split(s, "\n")
	re := regexp.MustCompile(`^` + kind + `\s+` + regexp.QuoteMeta(name) + `\s*[({]`)
	for i, l := range lines {
		if re.MatchString(strings.TrimSpace(l)) {
			return commentBefore(lines, i) + "\n" + trailing(l)
		}
	}
	t.Fatalf("%s %s not found in %s", kind, name, evalProto)
	return ""
}

func blockLines(t *testing.T, s, kind, name string) []string {
	t.Helper()
	lines := strings.Split(s, "\n")
	re := regexp.MustCompile(`^` + kind + `\s+` + regexp.QuoteMeta(name) + `\s*\{`)
	for i, l := range lines {
		if re.MatchString(strings.TrimSpace(l)) {
			depth := 0
			for j := i; j < len(lines); j++ {
				depth += strings.Count(lines[j], "{") - strings.Count(lines[j], "}")
				if depth == 0 {
					return lines[i : j+1]
				}
			}
		}
	}
	t.Fatalf("%s %s not found in %s", kind, name, evalProto)
	return nil
}

func fieldDoc(t *testing.T, s, msg, field string) string {
	t.Helper()
	body := blockLines(t, s, "message", msg)
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(field) + `\s*=\s*\d+`)
	for i, l := range body {
		if i > 0 && re.MatchString(l) {
			return commentBefore(body, i) + "\n" + trailing(l)
		}
	}
	t.Fatalf("field %s.%s not found in %s", msg, field, evalProto)
	return ""
}

func needAll(t *testing.T, what, doc string, subs ...string) {
	t.Helper()
	low := strings.ToLower(doc)
	for _, s := range subs {
		if !strings.Contains(low, strings.ToLower(s)) {
			t.Errorf("%s: comment lacks %q; got:\n%s", what, s, strings.TrimSpace(doc))
		}
	}
}

func needAny(t *testing.T, what, doc string, subs ...string) {
	t.Helper()
	low := strings.ToLower(doc)
	for _, s := range subs {
		if strings.Contains(low, strings.ToLower(s)) {
			return
		}
	}
	t.Errorf("%s: comment lacks any of %q; got:\n%s", what, subs, strings.TrimSpace(doc))
}

func enumValues(t *testing.T, fd protoreflect.FileDescriptor, name string) map[string]int32 {
	t.Helper()
	ed := fd.Enums().ByName(protoreflect.Name(name))
	if ed == nil {
		t.Fatalf("enum %s missing", name)
	}
	got := map[string]int32{}
	for i := 0; i < ed.Values().Len(); i++ {
		v := ed.Values().Get(i)
		got[string(v.Name())] = int32(v.Number())
	}
	return got
}

func sameEnum(t *testing.T, name string, got, want map[string]int32) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("enum %s = %v, want %v", name, got, want)
	}
}

// Scenario: The package builds and is backward compatible
func TestEvalContractShape(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, protoRel)
	if out, err := run(t, dir, "buf", "lint"); err != nil {
		t.Errorf("buf lint failed: %v\n%s", err, out)
	}
	if out, err := run(t, dir, "buf", "breaking", "--against", baseInput(t, root)); err != nil {
		t.Errorf("buf breaking against base failed: %v\n%s", err, out)
	}
	fd := evalFile(t)
	if got := string(fd.Package()); got != evalPkg {
		t.Errorf("package = %s, want %s", got, evalPkg)
	}
	want := map[string][]string{
		"LabelingService":  {"NextTask", "SubmitLabel"},
		"EvalAdminService": {"CreateBatch", "GetBatchReport", "ListLabelerStats", "GetJudgeAgreement", "ListReviewItems", "ResolveReviewItem", "RecordEvalRun"},
		"FeedbackService":  {"RecordAssistantFeedback"},
	}
	if fd.Services().Len() != len(want) {
		t.Errorf("services = %d, want %d", fd.Services().Len(), len(want))
	}
	total := 0
	for svc, rpcs := range want {
		sd := fd.Services().ByName(protoreflect.Name(svc))
		if sd == nil {
			t.Errorf("service %s missing", svc)
			continue
		}
		var got []string
		for i := 0; i < sd.Methods().Len(); i++ {
			m := sd.Methods().Get(i)
			got = append(got, string(m.Name()))
			if string(m.Input().Name()) != string(m.Name())+"Request" || string(m.Output().Name()) != string(m.Name())+"Response" {
				t.Errorf("%s.%s = (%s) returns (%s)", svc, m.Name(), m.Input().Name(), m.Output().Name())
			}
		}
		total += len(got)
		sort.Strings(got)
		w := append([]string(nil), rpcs...)
		sort.Strings(w)
		if fmt.Sprint(got) != fmt.Sprint(w) {
			t.Errorf("%s rpcs = %v, want %v", svc, got, w)
		}
	}
	if total != 10 {
		t.Errorf("total rpcs = %d, want 10", total)
	}
}

func hashFile(t *testing.T, p string) [32]byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return sha256.Sum256(b)
}

// Scenario: A breaking edit is rejected
func TestBreakingGateRejectsRenumber(t *testing.T) {
	root := repoRoot(t)
	orig := filepath.Join(root, protoRel)
	before := hashFile(t, filepath.Join(orig, filepath.FromSlash(evalProto)))
	baseDir, modDir := t.TempDir(), t.TempDir()
	for _, d := range []string{baseDir, modDir} {
		if out, err := run(t, root, "cp", "-R", orig+"/.", d); err != nil {
			t.Fatalf("copy proto tree: %v\n%s", err, out)
		}
	}
	f := filepath.Join(modDir, filepath.FromSlash(evalProto))
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatalf("read %s: %v", evalProto, err)
	}
	lines := strings.Split(string(b), "\n")
	re := regexp.MustCompile(`^(\s*[A-Za-z_.][A-Za-z0-9_.<>, ]*\s+task_id\s*=\s*)\d+(;.*)$`)
	changed := false
	for i, l := range lines {
		if re.MatchString(l) {
			lines[i] = re.ReplaceAllString(l, "${1}99${2}")
			changed = true
			break
		}
	}
	if !changed {
		t.Fatalf("no task_id field found to renumber in %s", evalProto)
	}
	if err := os.WriteFile(f, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, modDir, "buf", "breaking", "--against", baseDir)
	if err == nil {
		t.Fatalf("buf breaking accepted a renumbered field; output:\n%s", out)
	}
	if !strings.Contains(out, "task_id") {
		t.Errorf("buf breaking failed but does not name the field; output:\n%s", out)
	}
	if after := hashFile(t, filepath.Join(orig, filepath.FromSlash(evalProto))); after != before {
		t.Errorf("working tree eval.proto was modified")
	}
}

// Scenario: BlindTask has only the allowed fields
func TestBlindTaskFields(t *testing.T) {
	shape(t, evalFile(t), "BlindTask", map[string]string{
		"task_id": "string", "question": "string", "answer": "string", "cards": card, "context": "string",
	})
}

// Scenario: Card has only the display fields
func TestCardShape(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "Card", map[string]string{"title": "string", "price": "int64", "currency": "string", "image_url": "string"})
	for _, n := range fieldNames(t, fd, "Card") {
		if n == "image_url" {
			continue
		}
		for _, tok := range tokens(n) {
			switch tok {
			case "id", "listing", "link", "url", "discount", "rating", "source", "provenance":
				t.Errorf("Card.%s has forbidden token %q", n, tok)
			}
		}
	}
}

// Scenario: BlindTask and ReviewItem use the same Card
func TestCardUsedByBlindTaskAndReviewItem(t *testing.T) {
	fd := evalFile(t)
	for _, m := range []string{"BlindTask", "ReviewItem"} {
		md := fd.Messages().ByName(protoreflect.Name(m))
		if md == nil {
			t.Errorf("message %s missing", m)
			continue
		}
		f := md.Fields().ByName("cards")
		if f == nil {
			t.Errorf("%s.cards missing", m)
			continue
		}
		if !f.IsList() || f.Message() == nil || string(f.Message().FullName()) != "platform.eval.v1.Card" {
			t.Errorf("%s.cards = %s, want repeated platform.eval.v1.Card", m, kindOf(f))
		}
	}
}

// Scenario: NextTaskResponse shape
func TestNextTaskResponseShape(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "NextTaskResponse", map[string]string{"task": "optional message:platform.eval.v1.BlindTask", "remaining": "int32"})
	needAll(t, "NextTaskResponse.remaining", fieldDoc(t, src(t), "NextTaskResponse", "remaining"), "still queued", "after the returned", "0")
}

// Scenario: No forbidden field name reaches a labeller-facing message
func TestLabelerFacingMessagesAreBlind(t *testing.T) {
	fd := evalFile(t)
	for _, m := range []string{"NextTaskResponse", "BlindTask", "Card", "SubmitLabelResponse"} {
		noTokens(t, fd, m, "verdict", "judge", "source", "arm", "model", "trace", "batch", "gold", "control", "labeler")
	}
	if n := fieldNames(t, fd, "SubmitLabelResponse"); len(n) != 0 {
		t.Errorf("SubmitLabelResponse has fields %v, want none", n)
	}
}

// Scenario: Verdict enum values
func TestVerdictEnum(t *testing.T) {
	sameEnum(t, "Verdict", enumValues(t, evalFile(t), "Verdict"),
		map[string]int32{"VERDICT_UNSPECIFIED": 0, "VERDICT_PASS": 1, "VERDICT_FAIL": 2})
}

// Scenario: SubmitLabelRequest shape and limits
func TestSubmitLabelRequestShape(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "SubmitLabelRequest", map[string]string{
		"task_id": "string", "verdict": "enum:platform.eval.v1.Verdict", "critique": "string", "edited_answer": "string",
	})
	shape(t, fd, "SubmitLabelResponse", map[string]string{})
	s := src(t)
	needAll(t, "SubmitLabelRequest.critique", fieldDoc(t, s, "SubmitLabelRequest", "critique"), "required", "FAIL", "2000", "code point")
	needAll(t, "SubmitLabelRequest.edited_answer", fieldDoc(t, s, "SubmitLabelRequest", "edited_answer"), "8000", "code point")
}

// Scenario: Verdict has no value beyond pass and fail
func TestVerdictEnumHasNoExtraValues(t *testing.T) {
	got := enumValues(t, evalFile(t), "Verdict")
	if len(got) != 3 {
		t.Errorf("Verdict has %d values %v, want exactly 3", len(got), got)
	}
	if got["VERDICT_UNSPECIFIED"] != 0 {
		t.Errorf("VERDICT_UNSPECIFIED must be 0, got %v", got)
	}
}

// Scenario: CreateBatchRequest shape
func TestCreateBatchRequestShape(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "CreateBatchRequest", map[string]string{
		"size": "int32", "criterion": "string", "audience": "enum:platform.eval.v1.Audience",
		"features": "repeated string", "gold_ratio": "double", "repeat_ratio": "double", "double_ratio": "double",
	})
	sameEnum(t, "Audience", enumValues(t, fd, "Audience"),
		map[string]int32{"AUDIENCE_UNSPECIFIED": 0, "AUDIENCE_SYNTHETIC": 1, "AUDIENCE_REAL": 2, "AUDIENCE_BOTH": 3})
}

// Scenario: Batch limits are documented
func TestCreateBatchLimitsDocumented(t *testing.T) {
	s := src(t)
	needAny(t, "CreateBatchRequest.size", fieldDoc(t, s, "CreateBatchRequest", "size"), "1..500", "1 to 500")
	for _, f := range []string{"gold_ratio", "repeat_ratio", "double_ratio"} {
		needAny(t, "CreateBatchRequest."+f, fieldDoc(t, s, "CreateBatchRequest", f), "0..0.5", "0 to 0.5")
	}
	all := declDoc(t, s, "message", "CreateBatchRequest") + "\n" + fieldDoc(t, s, "CreateBatchRequest", "audience")
	needAll(t, "CreateBatchRequest audience", all, "synthetic-only")
}

// Scenario: CreateBatchResponse and GetBatchReport shapes
func TestBatchReportShapes(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "CreateBatchResponse", map[string]string{"batch_id": "string"})
	shape(t, fd, "GetBatchReportRequest", map[string]string{"batch_id": "string"})
	shape(t, fd, "GetBatchReportResponse", map[string]string{
		"batch_id": "string", "size": "int32", "ordinary_done": "int32", "controls_done": "int32",
		"shortfall_double": "int32", "shortfall_gold": "int32",
	})
}

// Scenario: ListLabelerStats shape exposes a pseudonym only
func TestLabelerStatsShapeIsPseudonymous(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "ListLabelerStatsRequest", map[string]string{"page_size": "int32", "page_token": "string"})
	shape(t, fd, "ListLabelerStatsResponse", map[string]string{"stats": "repeated message:platform.eval.v1.LabelerStat", "next_page_token": "string"})
	shape(t, fd, "LabelerStat", map[string]string{
		"labeler_pseudonym": "string", "gold_accuracy": "double", "self_consistency": "double",
		"kappa": "double", "control_samples": "int32", "weight": "double",
	})
	noTokens(t, fd, "LabelerStat", "username", "email", "user", "phone")
	for _, n := range fieldNames(t, fd, "LabelerStat") {
		if n == "labeler_id" {
			t.Errorf("LabelerStat has labeler_id")
		}
	}
}

// Scenario: GetJudgeAgreement shape
func TestJudgeAgreementShape(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "GetJudgeAgreementRequest", map[string]string{"from_day": "string", "to_day": "string", "judge": "string"})
	shape(t, fd, "GetJudgeAgreementResponse", map[string]string{"rows": "repeated message:platform.eval.v1.JudgeAgreement"})
	shape(t, fd, "JudgeAgreement", map[string]string{
		"judge": "string", "day": "string", "precision_fail": "double", "recall_fail": "double", "compared": "int32",
	})
}

// Scenario: A list or report request with a page size over 100 is documented as invalid
func TestPageSizeBoundDocumented(t *testing.T) {
	s := src(t)
	for _, m := range []string{"ListLabelerStatsRequest", "ListReviewItemsRequest"} {
		needAll(t, m+".page_size", fieldDoc(t, s, m, "page_size"), "100", "INVALID_ARGUMENT")
	}
}

// Scenario: Report RPCs document the admin scope
func TestReportRpcsDocumentAdminScope(t *testing.T) {
	s := src(t)
	for _, r := range []string{"GetBatchReport", "ListLabelerStats", "GetJudgeAgreement"} {
		needAll(t, "EvalAdminService."+r, declDoc(t, s, "rpc", r), "eval.admin")
	}
}

// Scenario: RecordEvalRunRequest shape
func TestRecordEvalRunShape(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "RecordEvalRunRequest", map[string]string{
		"run_id": "string", "commit_sha": "string", "suite": "string",
		"results": "repeated message:platform.eval.v1.FeatureResult",
	})
}

// Scenario: Feedback message shapes
func TestFeedbackShapes(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "RecordAssistantFeedbackRequest", map[string]string{"request_id": "string", "helpful": "bool"})
	shape(t, fd, "RecordAssistantFeedbackResponse", map[string]string{"stored": "bool"})
}

// Scenario: Limits documented
func TestPagingAndSizeLimitsDocumented(t *testing.T) {
	fd := evalFile(t)
	for _, m := range []string{"ListLabelerStatsRequest", "ListReviewItemsRequest"} {
		shape(t, fd, m, map[string]string{"page_size": "int32", "page_token": "string"})
	}
	for _, m := range []string{"ListLabelerStatsResponse", "ListReviewItemsResponse"} {
		md := fd.Messages().ByName(protoreflect.Name(m))
		if md == nil {
			t.Errorf("message %s missing", m)
			continue
		}
		f := md.Fields().ByName("next_page_token")
		if f == nil || kindOf(f) != "string" {
			t.Errorf("%s.next_page_token missing or not string", m)
		}
	}
	if fd.Messages().ByName("PageRequest") != nil {
		t.Errorf("message PageRequest must not exist")
	}
	s := src(t)
	for _, m := range []string{"ListLabelerStatsRequest", "ListReviewItemsRequest"} {
		needAll(t, m+".page_size", fieldDoc(t, s, m, "page_size"), "100")
	}
	needAll(t, "BlindTask.context", fieldDoc(t, s, "BlindTask", "context"), "16 KiB")
}

// Scenario: A feedback request carries no user identity
func TestFeedbackRequestHasNoUserId(t *testing.T) {
	noTokens(t, evalFile(t), "RecordAssistantFeedbackRequest", "user", "uid", "principal", "subject", "account")
}

// Scenario: Review item shapes
func TestReviewItemShapes(t *testing.T) {
	fd := evalFile(t)
	shape(t, fd, "ListReviewItemsRequest", map[string]string{"page_size": "int32", "page_token": "string"})
	shape(t, fd, "ListReviewItemsResponse", map[string]string{"items": "repeated message:platform.eval.v1.ReviewItem", "next_page_token": "string"})
	shape(t, fd, "ReviewItem", map[string]string{
		"item_id": "string", "question": "string", "answer": "string", "cards": card,
		"created_at": "message:google.protobuf.Timestamp",
	})
	shape(t, fd, "ResolveReviewItemRequest", map[string]string{
		"item_id": "string", "verdict": "enum:platform.eval.v1.Verdict", "reason": "string",
		"reason_code": "enum:platform.eval.v1.ReviewRejectReason",
	})
	shape(t, fd, "ResolveReviewItemResponse", map[string]string{})
}

// Scenario: ReviewItem hides guard information
func TestReviewItemIsBlind(t *testing.T) {
	noTokens(t, evalFile(t), "ReviewItem", "guard", "feature", "arm", "source", "verdict", "model")
}

// Scenario: Resolve rules are documented
func TestResolveRulesDocumented(t *testing.T) {
	s := src(t)
	needAll(t, "ResolveReviewItemRequest.reason", fieldDoc(t, s, "ResolveReviewItemRequest", "reason"), "required", "FAIL", "500", "code point")
	needAll(t, "ResolveReviewItem", declDoc(t, s, "rpc", "ResolveReviewItem"), "FAILED_PRECONDITION")
}

// Scenario: Scopes appear in the descriptors
func TestScopesDocumented(t *testing.T) {
	s := src(t)
	needAll(t, "LabelingService", declDoc(t, s, "service", "LabelingService"), "eval.label")
	needAll(t, "EvalAdminService", declDoc(t, s, "service", "EvalAdminService"), "eval.admin")
	needAll(t, "FeedbackService", declDoc(t, s, "service", "FeedbackService"), "ai:use")
	needAll(t, "RecordEvalRun", declDoc(t, s, "rpc", "RecordEvalRun"), "eval.run")
}

// Scenario: A scope is not granted to a role where documented otherwise
func TestEvalRunScopeNotRoleGranted(t *testing.T) {
	needAll(t, "RecordEvalRun", declDoc(t, src(t), "rpc", "RecordEvalRun"), "eval.run", "service-ai", "no role")
}
