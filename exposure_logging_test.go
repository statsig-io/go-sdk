package statsig

import (
	"testing"
)

func TestExposureLogging(t *testing.T) {
	events := []Event{}

	testServer := getTestServer(testServerOptions{
		onLogEvent: func(newEvents []map[string]interface{}) {
			for _, newEvent := range newEvents {
				eventTyped := convertToExposureEvent(newEvent)
				events = append(events, eventTyped)
			}
		},
	})

	opt := &Options{
		API:                  testServer.URL,
		Environment:          Environment{Tier: "test"},
		OutputLoggerOptions:  getOutputLoggerOptionsForTest(t),
		StatsigLoggerOptions: getStatsigLoggerOptionsForTest(t),
	}

	user := User{UserID: "some_user_id", Email: "someuser@statsig.com"}

	start := func() {
		events = []Event{}
		InitializeWithOptions("secret-key", opt)
	}

	t.Run("logs exposures for all API", func(t *testing.T) {
		start()
		gateValue := CheckGate(user, "always_on_gate")
		gate := GetGate(User{UserID: "some_user_id_again", Email: "someuser@statsig.com"}, "always_on_gate")
		config := GetConfig(user, "test_config")
		experiment := GetExperiment(user, "sample_experiment")
		layer := GetLayer(user, "a_layer")
		layer.GetString("experiment_param", "")
		layerNameExist, existOk := GetExperimentLayer("sample_experiment")
		_, nonExistOk := GetExperimentLayer("non_exist_experiment")
		ShutdownAndDangerouslyClearInstance()

		if len(events) != 5 {
			t.Errorf("Should receive exactly 5 log_events")
		}

		if !existOk {
			t.Errorf("Layer name should exist for experiment sample_experiment")
		}

		if layerNameExist != "a_layer" {
			t.Errorf("Layer name should be a_layer for experiment sample_experiment")
		}

		if nonExistOk {
			t.Errorf("Layer name should not exist for non_exist_experiment")
		}

		if gateValue != gate.Value {
			t.Errorf("CheckGate and GetGate returned different results: %+v vs %+v", gateValue, gate.Value)
		}
		if gate.GroupName != "everyone" {
			t.Errorf("Gate expected group name %+v but received %+v", "everyone", gate.GroupName)
		}
		if config.GroupName != "statsig email" {
			t.Errorf("Config expected group name %+v but received %+v", "statsig email", config.GroupName)
		}
		if experiment.GroupName != "Control" {
			t.Errorf("Experiment expected group name %+v but received %+v", "Control", experiment.GroupName)
		}
		if layer.GroupName != "Control" {
			t.Errorf("Layer expected group name %+v but received %+v", "Control", layer.GroupName)
		}
	})

	//

	t.Run("does not log for exposure logging disabled API", func(t *testing.T) {
		start()
		CheckGateWithExposureLoggingDisabled(user, "always_on_gate")
		GetGateWithExposureLoggingDisabled(user, "always_on_gate")
		GetConfigWithExposureLoggingDisabled(user, "test_config")
		GetExperimentWithExposureLoggingDisabled(user, "sample_experiment")
		layer := GetLayerWithExposureLoggingDisabled(user, "a_layer")
		layer.GetString("experiment_param", "")
		ShutdownAndDangerouslyClearInstance()

		if len(events) != 0 {
			t.Errorf("Should receive no log_event")
		}
	})

	//

	t.Run("logs for manually log exposure API", func(t *testing.T) {
		start()
		ManuallyLogGateExposure(user, "always_on_gate")
		ManuallyLogConfigExposure(user, "test_config")
		ManuallyLogExperimentExposure(user, "sample_experiment")
		ManuallyLogLayerParameterExposure(user, "a_layer", "experiment_param")
		ShutdownAndDangerouslyClearInstance()

		if len(events) != 4 {
			t.Errorf("Should receive exactly 4 log_events")
		}

		gateExposure := events[0]
		if gateExposure.EventName != "statsig::gate_exposure" {
			t.Errorf("Incorrect exposure name")
		}
		if gateExposure.Metadata["gate"] != "always_on_gate" {
			t.Errorf("Incorrect value for gate in metadata")
		}
		if gateExposure.Metadata["isManualExposure"] != "true" {
			t.Errorf("Incorrect value for isManualExposure in metadata")
		}
		configExposure := events[1]
		if configExposure.EventName != "statsig::config_exposure" {
			t.Errorf("Incorrect exposure name")
		}
		if configExposure.Metadata["config"] != "test_config" {
			t.Errorf("Incorrect value for config in metadata")
		}
		if configExposure.Metadata["isManualExposure"] != "true" {
			t.Errorf("Incorrect value for isManualExposure in metadata")
		}
		experimentExposure := events[2]
		if experimentExposure.EventName != "statsig::config_exposure" {
			t.Errorf("Incorrect exposure name")
		}
		if experimentExposure.Metadata["config"] != "sample_experiment" {
			t.Errorf("Incorrect value for config in metadata")
		}
		if experimentExposure.Metadata["isManualExposure"] != "true" {
			t.Errorf("Incorrect value for isManualExposure in metadata")
		}
		layerExposure := events[3]
		if layerExposure.EventName != "statsig::layer_exposure" {
			t.Errorf("Incorrect exposure name")
		}
		if layerExposure.Metadata["config"] != "a_layer" {
			t.Errorf("Incorrect value for config in metadata")
		}
		if layerExposure.Metadata["isManualExposure"] != "true" {
			t.Errorf("Incorrect value for isManualExposure in metadata")
		}
	})

	defer testServer.Close()

}

// Disabled evaluations must not consume the next logged exposure's dedupe key.
func TestDisabledEvaluationsPreserveLaterExposure(t *testing.T) {
	cases := []struct {
		name      string
		disabled  func(*Client, User)
		logged    func(*Client, User)
		eventName ExposureEventName
	}{
		{"experiment", func(c *Client, u User) {
			c.GetExperimentWithOptions(u, "sample_experiment", &GetExperimentOptions{DisableLogExposures: true})
		}, func(c *Client, u User) { c.GetExperiment(u, "sample_experiment") }, ConfigExposureEventName},
		{"manual_experiment", func(c *Client, u User) {
			c.GetExperimentWithOptions(u, "sample_experiment", &GetExperimentOptions{DisableLogExposures: true})
		}, func(c *Client, u User) { c.ManuallyLogExperimentExposure(u, "sample_experiment") }, ConfigExposureEventName},
		{"gate", func(c *Client, u User) { c.CheckGateWithExposureLoggingDisabled(u, "always_on_gate") },
			func(c *Client, u User) { c.CheckGate(u, "always_on_gate") }, GateExposureEventName},
		{"config", func(c *Client, u User) { c.GetConfigWithExposureLoggingDisabled(u, "test_config") },
			func(c *Client, u User) { c.GetConfig(u, "test_config") }, ConfigExposureEventName},
		{"layer_parameter", func(c *Client, u User) {
			layer := c.GetLayerWithExposureLoggingDisabled(u, "a_layer")
			layer.GetString("experiment_param", "")
		}, func(c *Client, u User) {
			layer := c.GetLayer(u, "a_layer")
			layer.GetString("experiment_param", "")
		}, LayerExposureEventName},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, sequence := range []string{"disabled_first", "ordinary_only", "different_user", "logged_then_disabled"} {
				t.Run(sequence, func(t *testing.T) {
					received := make(chan map[string]interface{}, 16)
					server := getTestServer(testServerOptions{
						onLogEvent: func(events []map[string]interface{}) {
							for _, event := range events {
								received <- event
							}
						},
					})
					defer server.Close()
					client := NewClientWithOptions("secret-key", &Options{
						API:                  server.URL,
						Environment:          Environment{Tier: "test"},
						DisableIdList:        true,
						OutputLoggerOptions:  getOutputLoggerOptionsForTest(t),
						StatsigLoggerOptions: getStatsigLoggerOptionsForTest(t),
					})
					user := User{UserID: "some_user_id"}
					want := 1
					switch sequence {
					case "disabled_first":
						tc.disabled(client, user)
						tc.disabled(client, user)
						if got := len(client.logger.events); got != 0 {
							t.Fatalf("disabled evaluations queued %d events", got)
						}
					case "different_user":
						tc.logged(client, User{UserID: "another_user"})
						want = 2
					case "logged_then_disabled":
						tc.logged(client, user)
						tc.disabled(client, user)
					}
					tc.logged(client, user)
					tc.logged(client, user)
					client.Shutdown()
					close(received)
					got := 0
					for event := range received {
						if event["eventName"] == string(tc.eventName) {
							got++
							if tc.name == "manual_experiment" {
								metadata := event["metadata"].(map[string]interface{})
								if metadata["isManualExposure"] != "true" {
									t.Error("manual exposure metadata missing")
								}
							}
						}
					}
					if got != want {
						t.Errorf("received %d exposures, want %d", got, want)
					}
				})
			}
		})
	}
}
