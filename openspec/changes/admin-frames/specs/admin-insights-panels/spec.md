## ADDED Requirements

### Requirement: The overview speaks to staff and keeps engineer tools apart

`/admin/cockpit` SHALL be in Vietnamese. It SHALL show orders, revenue, recent orders and the reports first, and gateway load, service health, tracking quality, traces and tool links under the heading "Công cụ cho kỹ sư". A link to Jaeger, Kafka UI or Grafana, and the list of traces for Jaeger, SHALL be drawn only when `JAEGER_UI_URL`, `KAFKA_UI_URL` or `GRAFANA_URL` holds an `http` or `https` address.

#### Scenario: Admin frames: Engineer tools stand apart
- **WHEN** staff open the overview with all addresses configured
- **THEN** the overview is Vietnamese, and health, traces and tool links are under the engineer heading
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `puts the engineer tools under their own heading`; `apps/admin/src/features/admin/Cockpit.test.tsx` `speaks Vietnamese to staff`

#### Scenario: Admin frames: A tool without an address is not offered
- **WHEN** only `GRAFANA_URL` is configured
- **THEN** only Grafana is linked and no trace list is drawn
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `offers no tool whose address is not configured`; `apps/admin/src/lib/engineerTools.test.ts` `offers no tool without an address`

### Requirement: A report form keeps the choices of the other reports

Sending the form of one report on the overview SHALL keep the window, the weeks, the range and the flag of the others.

#### Scenario: Admin frames: A report form keeps the other choices
- **WHEN** staff send the form of one report
- **THEN** the address keeps the choices of the other reports
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/InsightsSection.test.tsx` `keeps the other choices when one report form is sent`
