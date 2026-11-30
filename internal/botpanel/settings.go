package botpanel

import (
	"errors"
	"net/http"
	"reflect"

	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// The sources of a setting's value.
const (
	sourcePanel = "panel"
	sourceFlag  = "flag"
)

// settingView is one setting of the Settings page: its value in effect,
// whether the panel saved it or it is its flag's, when a change applies
// and, for a number, its flag's bounds.
type settingView struct {
	Name    string              `json:"name"`
	Flag    string              `json:"flag"`
	Value   any                 `json:"value"`
	Source  string              `json:"source"`
	Applies botregistry.Applies `json:"applies"`
	Min     *int64              `json:"min,omitempty"`
	Max     *int64              `json:"max,omitempty"`
}

type settingsView struct {
	Settings []settingView `json:"settings"`
}

// settings answers every setting in the panel's order.
func (p *Panel) settings(w http.ResponseWriter, r *http.Request) {
	v, err := p.settingsView(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// setSettings saves and applies the settings the body sets, each in its
// flag's bounds (botregistry.Settings), and answers every setting.
func (p *Panel) setSettings(w http.ResponseWriter, r *http.Request) {
	var patch botregistry.Settings
	if err := readJSON(r, &patch); err != nil {
		writeErr(w, err)
		return
	}
	if reflect.DeepEqual(patch, botregistry.Settings{}) {
		writeErr(w, badRequest(errors.New("no setting")))
		return
	}
	if err := p.cfg.Supervisor.SetSettings(r.Context(), patch); err != nil {
		writeErr(w, err)
		return
	}
	p.settings(w, r)
}

func (p *Panel) settingsView(r *http.Request) (settingsView, error) {
	effective, saved, err := p.cfg.Supervisor.Settings(r.Context())
	if err != nil {
		return settingsView{}, err
	}
	v := settingsView{Settings: []settingView{}}
	for _, st := range botregistry.SettingList() {
		sv := settingView{Name: st.Name, Flag: st.Flag, Value: st.Value(effective), Source: sourceFlag, Applies: st.Applies}
		if st.Value(saved) != nil {
			sv.Source = sourcePanel
		}
		if st.Min != 0 || st.Max != 0 {
			sv.Min, sv.Max = &st.Min, &st.Max
		}
		v.Settings = append(v.Settings, sv)
	}
	return v, nil
}
