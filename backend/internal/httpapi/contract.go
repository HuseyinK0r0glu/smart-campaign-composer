package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"
	"campaign-composer/internal/i18n"
)

// This file translates between the domain and the generated contract types. The
// shape of the API is changed in contracts/openapi.yaml, not here.

var _ contract.ServerInterface = API{}

func toCampaign(c campaign.Campaign, lang string) contract.Campaign {
	out := contract.Campaign{
		Id: c.ID, Brief: c.Brief, Status: c.Status, Llm: c.LLM, Message: c.Message, Channels: toChannels(c.Channels),
		LanguageMode: c.LanguageMode, AbTest: c.ABTest, Texts: toTexts(c.Texts),
		Version: c.Version, CreatedAt: c.CreatedAt, ApprovedAt: c.ApprovedAt, ScheduledAt: c.ScheduledAt, StartProblem: c.StartProblem, CompletedAt: c.CompletedAt,
		RuleText: contract.RuleText{}, Issues: []contract.Issue{},
	}
	if c.Analysis != nil && c.Analysis.OK() {
		a := toAnalysis(*c.Analysis)
		out.Analysis = &a
		out.RuleText = c.Analysis.Rule.Describe(lang)
	}
	return out
}

func toAnalysis(a composer.Analysis) contract.Analysis {
	return contract.Analysis{Language: contract.CopyLanguage(a.Language), Channels: toChannels(a.Channels), Notes: append([]string{}, a.Notes...)}
}

func toVariant(k content.Key) *contract.Variant {
	if k.Variant == "" {
		return nil
	}
	return new(contract.Variant(k.Variant))
}

func toTexts(in []content.Text) []contract.Text {
	out := make([]contract.Text, len(in))
	for i, t := range in {
		out[i] = contract.Text{Language: contract.CopyLanguage(t.Language), Variant: toVariant(t.Key),
			Content: contract.Content{SmsBody: t.SMSBody, EmailSubject: t.EmailSubject, EmailBody: t.EmailBody}}
	}
	return out
}

func toAudience(a campaign.Audience) contract.Audience {
	out := contract.Audience{Matched: a.Matched, Sms: a.SMS, Email: a.Email, None: a.None, Groups: make([]contract.AudienceGroup, len(a.Groups))}
	for i, g := range a.Groups {
		out.Groups[i] = contract.AudienceGroup{Language: contract.CopyLanguage(g.Language), Variant: toVariant(g.Key), Sms: g.SMS, Email: g.Email, Longest: toVars(g.Longest), Sample: []contract.Vars{}}
		for _, v := range g.Sample {
			out.Groups[i].Sample = append(out.Groups[i].Sample, toVars(v))
		}
	}
	return out
}

func toVars(v content.Vars) contract.Vars {
	return contract.Vars{FirstName: v.FirstName, LastName: v.LastName, City: v.City}
}

func toChannels(in []string) []contract.Channel {
	out := make([]contract.Channel, len(in))
	for i, ch := range in {
		out[i] = contract.Channel(ch)
	}
	return out
}

func toIssues(issues []content.Issue, lang string) []contract.Issue {
	out := make([]contract.Issue, len(issues))
	for i, is := range issues {
		out[i] = contract.Issue{Language: contract.CopyLanguage(is.Language), Variant: toVariant(is.Key), Field: contract.ContentField(is.Field), Message: is.Message.In(lang), Blocking: is.Blocking}
	}
	return out
}

func fromTexts(in []contract.Text) []content.Text {
	out := make([]content.Text, len(in))
	for i, t := range in {
		out[i] = content.Text{Key: content.Key{Language: string(t.Language), Variant: string(value(t.Variant))},
			Draft: content.Draft{SMSBody: t.Content.SmsBody, EmailSubject: t.Content.EmailSubject, EmailBody: t.Content.EmailBody}}
	}
	return out
}

// value is an optional parameter or its zero value.
func value[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

// badParameter answers for parameters the generated router could not read.
func badParameter(w http.ResponseWriter, r *http.Request, err error) {
	var format *contract.InvalidParamFormatError
	switch {
	case !errors.As(err, &format) || format.ParamName != "id":
		fail(w, r, http.StatusBadRequest, i18n.New("A parameter in the address is not valid."))
	case strings.HasPrefix(r.URL.Path, "/api/users/"):
		fail(w, r, http.StatusNotFound, i18n.New("User not found."))
	default:
		fail(w, r, http.StatusNotFound, campaign.ErrNotFound)
	}
}
