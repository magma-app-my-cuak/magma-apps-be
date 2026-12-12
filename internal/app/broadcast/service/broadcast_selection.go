package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
)

var internationalPhone = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

type recipientSelector []byte

func newRecipientSelector(secret string) recipientSelector {
	if len(secret) < 32 {
		return nil
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("cuak:broadcast:phone:v1"))
	return mac.Sum(nil)
}

type broadcastSelection struct {
	recipients    []entity.BroadcastRecipient
	usersByPhone  map[string][]uuid.UUID
	exclusions    map[string]int
	freshUsers    int
	eligibleUsers int
}

func (s recipientSelector) selectRecipients(members []dto.MonitoringMember) (broadcastSelection, error) {
	result := broadcastSelection{
		recipients:   []entity.BroadcastRecipient{},
		usersByPhone: map[string][]uuid.UUID{},
		exclusions:   map[string]int{"stale_gps": 0, "no_sms_consent": 0, "missing_phone": 0, "invalid_phone": 0, "duplicate_phone": 0},
	}
	masked := map[string]string{}
	for _, member := range members {
		if member.Freshness != "fresh" {
			result.exclusions["stale_gps"]++
			continue
		}
		result.freshUsers++
		if !member.AllowSMS {
			result.exclusions["no_sms_consent"]++
			continue
		}
		if member.Phone == nil || strings.TrimSpace(*member.Phone) == "" {
			result.exclusions["missing_phone"]++
			continue
		}
		phone := normalizePhone(*member.Phone)
		if phone == "" {
			result.exclusions["invalid_phone"]++
			continue
		}
		result.eligibleUsers++
		mac := hmac.New(sha256.New, s)
		mac.Write([]byte(phone))
		hash := hex.EncodeToString(mac.Sum(nil))
		if len(result.usersByPhone[hash]) > 0 {
			result.exclusions["duplicate_phone"]++
		}
		result.usersByPhone[hash] = append(result.usersByPhone[hash], member.ID)
		masked[hash] = "+" + strings.Repeat("*", len(phone)-5) + phone[len(phone)-4:]
	}
	hashes := make([]string, 0, len(masked))
	for hash := range masked {
		hashes = append(hashes, hash)
	}
	slices.Sort(hashes)
	for _, hash := range hashes {
		users := result.usersByPhone[hash]
		slices.SortFunc(users, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		encoded, err := json.Marshal(users)
		if err != nil {
			return broadcastSelection{}, err
		}
		result.recipients = append(result.recipients, entity.BroadcastRecipient{
			PhoneHash: hash, MaskedPhone: masked[hash], ApprovedUsersJSON: string(encoded),
		})
	}
	return result, nil
}

func normalizePhone(value string) string {
	phone := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(strings.TrimSpace(value))
	if strings.HasPrefix(phone, "00") {
		phone = "+" + phone[2:]
	}
	if !internationalPhone.MatchString(phone) {
		return ""
	}
	return phone
}

func (s broadcastSelection) digest() ([]byte, error) {
	encoded, err := json.Marshal(s.usersByPhone)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(encoded)
	return hash[:], nil
}
