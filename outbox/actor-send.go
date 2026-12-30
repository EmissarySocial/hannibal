package outbox

import (
	"iter"
	"net"
	"net/url"
	"strings"

	"github.com/EmissarySocial/hannibal"
	"github.com/EmissarySocial/hannibal/delivery"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/remote"
	"github.com/benpate/remote/options"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/uri"
)

/******************************************
 * Sending Messages
 ******************************************/

// Send delivers a message to every recipient in the iterators, once each.
// https://www.w3.org/TR/activitypub/#delivery
func (actor *Actor) Send(message mapof.Any, recipients ...iter.Seq[string]) {

	const location = "hannibal.outbox.Actor.Send"

	// RULE: A nil Actor has no key to sign with, so it sends nothing
	if actor == nil {
		derp.Report(derp.Internal(location, "Actor cannot be nil. Nothing was sent."))
		return
	}

	// RULE: No recipient may see who was blind-copied, so one stripped copy is sent to everyone
	stripped, err := hannibal.StripBlindRecipients(message)

	if err != nil {
		derp.Report(derp.Wrap(err, location, "Unable to remove blind recipients"))
		return
	}

	// RULE: A recipient named more than once receives one copy
	sent := make(map[string]struct{})

	// Send the message to each recipient
	for _, iterator := range recipients {

		// RULE: A nil iterator names no one
		if iterator == nil {
			continue
		}

		for recipientID := range iterator {

			// RULE: Some recipients are never sent a message, such as the Public marker
			if !actor.canReceive(recipientID) {
				continue
			}

			if _, alreadySent := sent[recipientID]; alreadySent {
				continue
			}

			sent[recipientID] = struct{}{}

			// One failed delivery does not stop the others
			actor.sendOrReport(recipientID, stripped)
		}
	}
}

// SendOne sends a single message to a single recipient
func (actor *Actor) SendOne(recipientID string, message mapof.Any) error {

	// RULE: A nil Actor has no key to sign with
	if actor == nil {
		return derp.Internal("hannibal.outbox.actor.SendOne", "Actor cannot be nil", recipientID)
	}

	// RULE: No recipient may see who was blind-copied, at any level of the message
	stripped, err := hannibal.StripBlindRecipients(message)

	if err != nil {
		return derp.Wrap(err, "hannibal.outbox.actor.SendOne", "Unable to remove blind recipients", recipientID)
	}

	return actor.sendStripped(recipientID, stripped)
}

// canReceive returns TRUE if a recipient is someone that this Actor can send a message to
func (actor *Actor) canReceive(recipientID string) bool {

	// Don't send to empty recipients
	if recipientID == "" {
		return false
	}

	// Don't send to the magic public recipient, in any of its spellings
	if (delivery.Recipient{URL: recipientID}).IsPublic() {
		return false
	}

	// Don't send messages to myself
	return recipientID != actor.actorID
}

// sendOrReport delivers a message that contains no blind recipients to one recipient's inbox,
// and reports a failure instead of returning it
func (actor *Actor) sendOrReport(recipientID string, message map[string]any) {

	const location = "hannibal.outbox.Actor.sendOrReport"

	inboxURL, err := actor.inboxOf(recipientID)

	if err != nil {
		derp.Report(derp.Wrap(err, location, "Unable to find recipient's inbox", recipientID))
		return
	}

	// RULE: A collection that the message names, such as the followers in `cc`, has no
	// inbox of its own, and is skipped without a report
	if inboxURL == "" {
		return
	}

	if err := actor.post(inboxURL, message); err != nil {
		derp.Report(derp.Wrap(err, location, "Unable to send message", recipientID))
	}
}

// sendStripped delivers a message that contains no blind recipients to one recipient's inbox
func (actor *Actor) sendStripped(recipientID string, message map[string]any) error {

	const location = "hannibal.outbox.Actor.sendStripped"

	inboxURL, err := actor.inboxOf(recipientID)

	if err != nil {
		return derp.Wrap(err, location, "Unable to find recipient's inbox", recipientID)
	}

	// RULE: Only a recipient with an inbox can be sent anything. A collection has none.
	if inboxURL == "" {
		return derp.BadRequest(location, "Recipient has no inbox", recipientID)
	}

	return actor.post(inboxURL, message)
}

// inboxOf loads a recipient and returns their inbox URL. A collection has no inbox, and
// returns an empty string with no error.
func (actor *Actor) inboxOf(recipientID string) (string, error) {

	const location = "hannibal.outbox.Actor.inboxOf"

	// Use the recipientID to look up their inbox URL
	recipient := streams.NewDocument(recipientID, streams.WithClient(actor.getClient()))
	recipient, err := recipient.Load()

	if err != nil {
		return "", derp.Wrap(err, location, "Unable to load recipient", recipientID)
	}

	// RULE: A recipient's id must be on the origin that its document was loaded from. A document
	// chooses its own id, so only the URL that was loaded says whose server answered.
	if uri.NotSameOrigin(recipient.ID(), recipientID) {
		return "", derp.Forbidden(location, "Recipient's id is not on the host it was loaded from", "loaded: "+recipientID, "recipient: "+recipient.ID())
	}

	inboxURL := recipient.Inbox().ID()

	if inboxURL == "" {

		// A collection is ordinary addressing, and has no inbox
		if recipient.IsCollection() {
			return "", nil
		}

		return "", derp.BadRequest(location, "Recipient has no inbox", recipientID)
	}

	// RULE: The inbox must be on the origin the recipient was loaded from, so that a document
	// cannot aim the signed POST at another server
	if uri.NotSameOrigin(inboxURL, recipientID) {
		return "", derp.Forbidden(location, "Inbox is not on the recipient's host", "loaded: "+recipientID, "inbox: "+inboxURL)
	}

	return inboxURL, nil
}

// post signs a message that contains no blind recipients, and delivers it to an inbox
func (actor *Actor) post(inboxURL string, message map[string]any) error {

	const location = "hannibal.outbox.Actor.post"

	// RULE: InboxURL must be a valid URL
	inbox, err := url.Parse(inboxURL)

	if err != nil {
		return derp.Wrap(err, location, "Invalid Inbox URL", inboxURL)
	}

	// Prepare a transaction to send to target Actor's inbox
	transaction := remote.Post(inbox.String()).
		Accept(vocab.ContentTypeActivityPub).
		ContentType(vocab.ContentTypeActivityPub).
		With(SignRequest(*actor), options.TruncateResponse(streams.MaxResponseSize)).
		JSON(message)

	// RULE: A redirect is followed only on the inbox's own host and port, so the signed body
	// reaches no other server. remote refuses any other redirect with a 403.
	transaction.AllowHosts(redirectHost(inbox.String()))

	// RULE: By default, remote refuses to connect to non-public (private/loopback)
	// addresses to guard against SSRF. The Actor's allowPrivateIPs flag stays FALSE
	// in production; callers delivering to a local peer opt in via WithAllowPrivateIPs.
	transaction.AllowPrivateIPs(actor.allowPrivateIPs)

	if canDebug() {
		transaction.With(options.Debug())
	}

	// Send the transaction
	if err := transaction.Send(); err != nil {
		return derp.Wrap(err, location, "Unable to send ActivityPub request", inboxURL)
	}

	return nil
}

// redirectHost returns the host and port of an inbox, which is the only place that a delivery
// to it may be redirected. A URL with no host or no known port yields a value that matches nothing.
func redirectHost(inboxURL string) string {

	parsed, err := url.Parse(inboxURL)

	if err != nil {
		return ":"
	}

	port := parsed.Port()

	// A port that the URL leaves out is the default one for its scheme
	if port == "" {
		switch strings.ToLower(parsed.Scheme) {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}

	return net.JoinHostPort(strings.ToLower(parsed.Hostname()), port)
}
