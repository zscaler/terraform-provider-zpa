package zpa

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// App Connector Closest to App supports UDP applications (Limited Availability),
// so every application segment resource sends UDP ports together with
// select_connector_close_to_app = true instead of rejecting the configuration
// before calling the API (issue #713).
func TestApplicationSegments_UDPPortsWithConnectorCloseToApp(t *testing.T) {
	type crud = func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics
	cases := []struct {
		name     string
		resource *schema.Resource
		config   map[string]any
		id       string
		response any
		create   crud
		update   crud
	}{
		{"zpa_application_segment", resourceApplicationSegment(), appSegmentConfig(), "2001", appSegmentResponse(),
			resourceApplicationSegmentCreate, resourceApplicationSegmentUpdate},
		{"zpa_application_segment_browser_access", resourceApplicationSegmentBrowserAccess(), browserAccessConfig(), "ba1", browserAccessResponse(),
			resourceApplicationSegmentBrowserAccessCreate, resourceApplicationSegmentBrowserAccessUpdate},
		{"zpa_application_segment_inspection", resourceApplicationSegmentInspection(), inspectionSegmentConfig(), "ai1", inspectionSegmentResponse(),
			resourceApplicationSegmentInspectionCreate, resourceApplicationSegmentInspectionUpdate},
		{"zpa_application_segment_pra", resourceApplicationSegmentPRA(), praSegmentConfig(praApp("rdp.acme.com", "3389", "RDP")), "pra1", praSegmentResponse(rdpApp),
			resourceApplicationSegmentPRACreate, resourceApplicationSegmentPRAUpdate},
	}

	for _, tc := range cases {
		config := tc.config
		config["select_connector_close_to_app"] = true
		config["udp_port_range"] = []any{map[string]any{"from": "500", "to": "500"}}

		t.Run(tc.name+"/Create", func(t *testing.T) {
			fx := newUnitFixture(t)
			fx.catchAll(tc.id, tc.response)
			d := fx.resourceData(tc.resource, "", config)
			fx.run(tc.create, d)
			assertUDPWithConnectorCloseToApp(t, fx.body("POST", v1Path("application")))
		})

		t.Run(tc.name+"/Update", func(t *testing.T) {
			fx := newUnitFixture(t)
			fx.catchAll(tc.id, tc.response)
			d := fx.resourceData(tc.resource, tc.id, config)
			fx.run(tc.update, d)
			bodies := fx.requestBodies("PUT", v1Path("application", tc.id))
			if len(bodies) == 0 {
				t.Fatal("no update request was sent")
			}
			assertUDPWithConnectorCloseToApp(t, bodies[0])
		})
	}
}

func assertUDPWithConnectorCloseToApp(t *testing.T, body map[string]any) {
	t.Helper()
	if body["selectConnectorCloseToApp"] != true {
		t.Errorf("selectConnectorCloseToApp = %v, want true", body["selectConnectorCloseToApp"])
	}
	ranges, _ := body["udpPortRanges"].([]any)
	blocks, _ := body["udpPortRange"].([]any)
	if len(ranges) == 0 && len(blocks) == 0 {
		t.Errorf("request carries no UDP ports: udpPortRanges = %v, udpPortRange = %v", body["udpPortRanges"], body["udpPortRange"])
	}
}
