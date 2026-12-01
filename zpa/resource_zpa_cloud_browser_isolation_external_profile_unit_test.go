package zpa

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"

	"github.com/zscaler/zscaler-sdk-go/v3/tests/unit/common"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/zpa/services/cloudbrowserisolation/cbiprofilecontroller"
)

func cbiProfileConfig() map[string]any {
	return map[string]any{
		"name":            "Isolation profile",
		"banner_id":       "b1",
		"region_ids":      []any{"r1", "r2"},
		"certificate_ids": []any{"cc1"},
		"user_experience": []any{map[string]any{"session_persistence": true, "browser_in_browser": true}},
		"security_controls": []any{map[string]any{
			"copy_paste": "all", "upload_download": "none", "document_viewer": true, "allow_printing": true,
		}},
	}
}

func cbiProfileResponse() cbiprofilecontroller.IsolationProfile {
	return cbiprofilecontroller.IsolationProfile{
		ID: "p1", Name: "Isolation profile", BannerID: "b1",
		RegionIDs: []string{"r1", "r2"}, CertificateIDs: []string{"cc1"},
		UserExperience:   &cbiprofilecontroller.UserExperience{SessionPersistence: true, BrowserInBrowser: true},
		SecurityControls: &cbiprofilecontroller.SecurityControls{CopyPaste: "all", UploadDownload: "none", DocumentViewer: true, AllowPrinting: true},
	}
}

func TestResourceCBIExternalProfile_CRUD(t *testing.T) {
	testCRUD(t, crudSpec{
		resource:   resourceCBIExternalProfile(),
		config:     cbiProfileConfig(),
		id:         "p1",
		response:   cbiProfileResponse(),
		createPath: cbiPath("profiles"),
		itemPath:   cbiPath("profiles", "p1"),
		// import looks the profile up by name or ID
		importLookup: true,
		wantBody: map[string]any{
			"name": "Isolation profile", "bannerId": "b1",
			"regionIds": []any{"r1", "r2"}, "certificateIds": []any{"cc1"},
			"userExperience":   map[string]any{"sessionPersistence": true, "browserInBrowser": true},
			"securityControls": map[string]any{"copyPaste": "all", "uploadDownload": "none", "documentViewer": true},
		},
		wantState: map[string]any{
			"region_ids":        []any{"r1", "r2"},
			"security_controls": []any{map[string]any{"copy_paste": "all", "upload_download": "none"}},
		},
	})
}

// Create sends only the ID lists; the region, certificate and banner objects are left out.
func TestResourceCBIExternalProfile_CreateSendsIDsOnly(t *testing.T) {
	fx := newUnitFixture(t)
	fx.on("POST", cbiPath("profiles"), common.CreatedResponse(cbiProfileResponse()))
	fx.on("GET", cbiPath("profiles", "p1"), common.SuccessResponse(cbiProfileResponse()))

	d := fx.resourceData(resourceCBIExternalProfile(), "", cbiProfileConfig())
	fx.run(resourceCBIExternalProfileCreate, d)

	body := fx.body("POST", cbiPath("profiles"))
	for _, key := range []string{"regions", "certificates", "banner"} {
		if _, ok := body[key]; ok {
			t.Errorf("create request must not include %q: %v", key, body[key])
		}
	}
}

// When the API returns region and certificate objects without the ID lists,
// the IDs are taken from the objects.
func TestResourceCBIExternalProfile_ReadIDsFromObjects(t *testing.T) {
	fx := newUnitFixture(t)
	resp := cbiProfileResponse()
	resp.RegionIDs, resp.CertificateIDs, resp.BannerID = nil, nil, ""
	resp.Regions = []cbiprofilecontroller.Regions{{ID: "r1"}, {ID: "r2"}}
	resp.Certificates = []cbiprofilecontroller.Certificates{{ID: "cc1"}}
	resp.Banner = &cbiprofilecontroller.Banner{ID: "b1"}
	fx.on("GET", cbiPath("profiles", "p1"), common.SuccessResponse(resp))

	d := fx.resourceData(resourceCBIExternalProfile(), "p1", cbiProfileConfig())
	fx.run(resourceCBIExternalProfileRead, d)
	assertState(t, d, map[string]any{
		"region_ids": []any{"r1", "r2"}, "certificate_ids": []any{"cc1"}, "banner_id": "b1",
	})
}

func TestResourceCBIExternalProfile_RequiresTwoRegions(t *testing.T) {
	fx := newUnitFixture(t)
	config := cbiProfileConfig()
	config["region_ids"] = []any{"r1"}

	d := fx.resourceData(resourceCBIExternalProfile(), "", config)
	if msg := fx.runErr(resourceCBIExternalProfileCreate, d); !strings.Contains(msg, "at least 2 items") {
		t.Fatalf("expected a single region to be rejected, got %q", msg)
	}
	if n := len(fx.api.Server.AllRequests()); n != 0 {
		t.Errorf("no API call may be made, got %d", n)
	}
}

func cbiProfileConfigWithDeepLink(deepLink map[string]any) map[string]any {
	config := cbiProfileConfig()
	controls := config["security_controls"].([]any)[0].(map[string]any)
	controls["deep_link"] = []any{deepLink}
	return config
}

func securityControlsBody(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	controls, ok := body["securityControls"].(map[string]any)
	if !ok {
		t.Fatalf("request has no securityControls: %v", body)
	}
	return controls
}

// A disabled deep_link block (enabled = false, applications = []) is sent with
// enabled=false spelled out. Sending "deepLink": {} gets
// "securityControls.deepLink.enabled is required", and leaving deepLink out
// keeps deep linking on.
func TestResourceCBIExternalProfile_UpdateSendsDisabledDeepLink(t *testing.T) {
	fx := newUnitFixture(t)
	fx.on("GET", cbiPath("profiles", "p1"), common.SuccessResponse(cbiProfileResponse()))
	fx.on("PUT", cbiPath("profiles", "p1"), common.NoContentResponse())

	disabled := cbiProfileConfigWithDeepLink(map[string]any{"enabled": false, "applications": []any{}})
	d := fx.updateData(resourceCBIExternalProfile(), "p1", cbiProfileConfig(), disabled)
	fx.run(resourceCBIExternalProfileUpdate, d)

	controls := securityControlsBody(t, fx.body("PUT", cbiPath("profiles", "p1")))
	assertDisabledDeepLink(t, controls["deepLink"])
}

func assertDisabledDeepLink(t *testing.T, got any) {
	t.Helper()
	dl, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("deepLink must be sent as an object, got %v", got)
	}
	if enabled, ok := dl["enabled"]; !ok || enabled != false {
		t.Errorf("deepLink.enabled must be sent as false, got %v", dl)
	}
	if apps, ok := dl["applications"].([]any); !ok || len(apps) != 0 {
		t.Errorf("deepLink.applications must be sent as [], got %v", dl)
	}
}

// deep_link is Optional+Computed, so after the block is removed from config the
// prior state value is still read during update. It must still be well formed.
func TestResourceCBIExternalProfile_UpdateSendsDeepLinkKeptInState(t *testing.T) {
	fx := newUnitFixture(t)
	fx.on("GET", cbiPath("profiles", "p1"), common.SuccessResponse(cbiProfileResponse()))
	fx.on("PUT", cbiPath("profiles", "p1"), common.NoContentResponse())

	state := cbiProfileConfigWithDeepLink(map[string]any{"enabled": false, "applications": []any{}})
	config := cbiProfileConfig()
	config["description"] = "changed"
	d := fx.updateData(resourceCBIExternalProfile(), "p1", state, config)
	fx.run(resourceCBIExternalProfileUpdate, d)

	controls := securityControlsBody(t, fx.body("PUT", cbiPath("profiles", "p1")))
	assertDisabledDeepLink(t, controls["deepLink"])
}

// Turning deep linking off on a profile that has it on (the plan shows
// enabled = true -> false) sends enabled=false and clears the applications.
func TestResourceCBIExternalProfile_UpdateDisablesDeepLink(t *testing.T) {
	fx := newUnitFixture(t)
	fx.on("GET", cbiPath("profiles", "p1"), common.SuccessResponse(cbiProfileResponse()))
	fx.on("PUT", cbiPath("profiles", "p1"), common.NoContentResponse())

	state := cbiProfileConfigWithDeepLink(map[string]any{"enabled": true, "applications": []any{"test", "test1"}})
	config := cbiProfileConfigWithDeepLink(map[string]any{"enabled": false, "applications": []any{}})
	d := fx.updateData(resourceCBIExternalProfile(), "p1", state, config)
	fx.run(resourceCBIExternalProfileUpdate, d)

	controls := securityControlsBody(t, fx.body("PUT", cbiPath("profiles", "p1")))
	assertDisabledDeepLink(t, controls["deepLink"])
}

func TestResourceCBIExternalProfile_CreateSendsEnabledDeepLink(t *testing.T) {
	fx := newUnitFixture(t)
	resp := cbiProfileResponse()
	resp.SecurityControls.DeepLink = &cbiprofilecontroller.DeepLink{Enabled: true, Applications: []string{"app1", "app2"}}
	fx.on("POST", cbiPath("profiles"), common.CreatedResponse(resp))
	fx.on("GET", cbiPath("profiles", "p1"), common.SuccessResponse(resp))

	config := cbiProfileConfigWithDeepLink(map[string]any{"enabled": true, "applications": []any{"app1", "app2"}})
	d := fx.resourceData(resourceCBIExternalProfile(), "", config)
	fx.run(resourceCBIExternalProfileCreate, d)

	controls := securityControlsBody(t, fx.body("POST", cbiPath("profiles")))
	assertSubset(t, "deepLink", controls["deepLink"], map[string]any{
		"enabled": true, "applications": []any{"app1", "app2"},
	})
	assertState(t, d, map[string]any{
		"security_controls": []any{map[string]any{
			"deep_link": []any{map[string]any{"enabled": true, "applications": []any{"app1", "app2"}}},
		}},
	})
}

// When the API leaves deepLink out, state records an explicit disabled block,
// so a config with deep_link { enabled = false } plans no change.
func TestResourceCBIExternalProfile_DisabledDeepLinkHasNoDiff(t *testing.T) {
	fx := newUnitFixture(t)
	fx.on("GET", cbiPath("profiles", "p1"), common.SuccessResponse(cbiProfileResponse()))

	config := cbiProfileConfigWithDeepLink(map[string]any{"enabled": false, "applications": []any{}})
	r := resourceCBIExternalProfile()
	d := fx.resourceData(r, "p1", config)
	fx.run(resourceCBIExternalProfileRead, d)
	assertState(t, d, map[string]any{
		"security_controls": []any{map[string]any{
			"deep_link": []any{map[string]any{"enabled": false}},
		}},
	})

	planned, err := r.Diff(context.Background(), d.State(), terraform.NewResourceConfigRaw(config), fx.client)
	if err != nil {
		t.Fatalf("plan failed: %v", err)
	}
	if planned != nil && !planned.Empty() {
		for k, a := range planned.Attributes {
			if strings.Contains(k, "deep_link") {
				t.Errorf("unexpected deep_link diff %s: %q -> %q", k, a.Old, a.New)
			}
		}
	}
}
