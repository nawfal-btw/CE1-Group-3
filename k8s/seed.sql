-- Run once after migrations 000001-000005 in the NEW application database only.
-- Match these IDs when provisioning the four isolated Keycloak test accounts.
INSERT INTO agencies(id,name,agency_type) VALUES
 ('a0000000-0000-0000-0000-000000000001','K3s synthetic fire service','fire'),
 ('a0000000-0000-0000-0000-000000000004','K3s synthetic dispatch','dispatch');
INSERT INTO users(id,agency_id,name,role) VALUES
 ('c0000000-0000-0000-0000-000000000010','a0000000-0000-0000-0000-000000000001','K3s Site Administrator','site_administrator'),
 ('e0000000-0000-0000-0000-000000000001','a0000000-0000-0000-0000-000000000001','K3s Responder','responder'),
 ('d0000000-0000-0000-0000-000000000001','a0000000-0000-0000-0000-000000000004','K3s Dispatcher','dispatcher'),
 ('f0000000-0000-0000-0000-000000000001','a0000000-0000-0000-0000-000000000004','K3s Call Taker','call_taker');
INSERT INTO incident_options(incident_type) VALUES('structure_fire');
INSERT INTO incident_options(priority) VALUES('medium');
