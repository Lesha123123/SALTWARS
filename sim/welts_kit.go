package sim

// A large paid building plan has at most one physical carrier. The kit is
// the already-paid construction order, never a second resource or actor.
// Kept separate from salt cargo and from Classic/other races.
type weltsKit struct {
	courier   int
	source    int
	loaded    bool
	emergency bool // direct paid Brain, no physical kit to show
	tried     []int
}

func (g *Game) weltsLargePlan(p *playerState, kind string) bool {
	return g.standard && p != nil && p.Faction == "drift" && (kind == "hq" || kind == "yard")
}

func weltsReadySource(e *actor, owner int, kind string) bool {
	return e != nil && e.Owner == owner && e.Kind == kind && e.HP > 0 && e.Build >= 1 && !e.Moving && e.Morph == 0 && e.dismantler == 0
}

// Prefer the nearest owned ready Brain, regardless of allies or original
// starting HQ ID. Only a paid Brain rebuild may use an existing Assembler
// when no ready Brain survives. Failed route attempts are not a claim that
// the owner's source disappeared; a reachable alternative is tried first.
func (g *Game) weltsSource(p *playerState, kind string, at vec, tried []int) (source *actor, anyReady bool) {
	pick := func(k string) (*actor, bool) {
		var best *actor
		any := false
		for _, e := range g.solids {
			if !weltsReadySource(e, p.ID, k) {
				continue
			}
			any = true
			skipped := false
			for _, id := range tried {
				if e.ID == id {
					skipped = true
					break
				}
			}
			if skipped {
				continue
			}
			if best == nil || at.sub(pos(e)).len2() < at.sub(pos(best)).len2() ||
				at.sub(pos(e)).len2() == at.sub(pos(best)).len2() && e.ID < best.ID {
				best = e
			}
		}
		return best, any
	}
	source, anyReady = pick("hq")
	if source != nil || anyReady || kind != "hq" {
		return
	}
	return pick("yard")
}

func (g *Game) weltsCarrierActive(b *buildPlan) bool {
	u := g.alive(b.kit.courier)
	return u != nil && u.Owner == b.owner && u.Kind == "worker" && u.ord.kind == "build-plan" && u.ord.target == b.id
}

// Hook before the existing buildApproach. A group shares one paid plan and
// one kit. The first active worker in deterministic actor order carries it;
// if that worker is killed or reassigned, the next still-active reference
// must collect its own kit before it can settle the same existing payment.
// After actual pickup, source loss does not invalidate the carried kit.
func (g *Game) stepWeltsKit(p *playerState, u *actor, b *buildPlan) bool {
	if !g.weltsLargePlan(p, b.kind) {
		return true
	}
	k := &b.kit
	if !g.weltsCarrierActive(b) {
		*k = weltsKit{courier: u.ID}
		resetRoute(&u.ord)
	}
	if k.courier != u.ID {
		// A co-selected helper can start inside the reserved footprint.
		// Let it step out using the same physical approach rather than
		// leave it blocking the single real carrier indefinitely.
		r := g.spec(p, b.kind).Radius
		if distance(pos(u), b.site) < r+.18+u.spec.Radius {
			_ = g.buildApproach(u, b, r)
			if u.ord.failed >= maxPlanRetries {
				g.finishField(u, false)
			}
		}
		return false
	}
	if k.loaded {
		return true
	}
	if k.emergency {
		// Emergency direct placement is only valid while both source
		// types remain unavailable. A newly ready source before the
		// actual foundation returns this order to ordinary collection.
		source, _ := g.weltsSource(p, "hq", pos(u), nil)
		if source == nil {
			return true
		}
		k.emergency, k.source, k.tried = false, source.ID, nil
		resetRoute(&u.ord)
	}
	s := g.alive(k.source)
	// If a fallback Assembler is gone or a Brain has since become ready,
	// rebind before loading rather than traversing obsolete source paths.
	if s != nil && s.Kind == "yard" {
		if brain, ready := g.weltsSource(p, "yard", pos(u), nil); ready && brain != nil {
			s = nil
		}
	}
	if !weltsReadySource(s, p.ID, "hq") && !(b.kind == "hq" && weltsReadySource(s, p.ID, "yard")) {
		s, _ = g.weltsSource(p, b.kind, pos(u), k.tried)
		if s == nil {
			_, any := g.weltsSource(p, b.kind, pos(u), nil)
			if !any && b.kind == "hq" {
				// Paid emergency Brain, only if not a single ready source
				// is available. The normal placement and debit still apply.
				k.source, k.emergency = 0, true
				resetRoute(&u.ord)
				return true
			}
			if !any && b.kind == "yard" {
				g.failBuild(b, u, "Для Сборщика нужен готовый Мозг.")
			} else {
				g.failBuild(b, u, "Не удалось добраться до пункта получения комплекта.")
			}
			return false
		}
		k.source = s.ID
		resetRoute(&u.ord)
	}
	// The usual controlled ground approach uses real movement, obstruction
	// and line of sight. A new kit cannot appear by simply issuing an order
	// or getting near the eventual building site.
	if !g.fieldReachPoint(u, pos(s), s.spec.Radius, interactionRange(u, s)) {
		if u.ord.failed >= maxPlanRetries {
			k.tried = append(k.tried, s.ID)
			k.source = 0
			resetRoute(&u.ord)
		}
		return false
	}
	k.loaded = true
	resetRoute(&u.ord)
	// Do not walk from the pickup point towards the foundation in the
	// same simulation step; the next tick starts the delivery leg.
	return false
}

// Existing Plan remains the intended foundation; Action/DX/DY tell only the
// owner where the carrier is actually heading. Reuse the wire fields so old
// archives and the immutable entity/delta format need no new dependency.
func (g *Game) writeWeltsKitView(p *playerState, u *actor, b *buildPlan, v *Entity) {
	if !g.weltsLargePlan(p, b.kind) {
		return
	}
	k := &b.kit
	if !g.weltsCarrierActive(b) {
		k = &weltsKit{}
	}
	if k.courier != 0 && k.courier != u.ID {
		v.Action, v.DX, v.DY = "kit-wait", wirePos(u.X), wirePos(u.Y)
		return
	}
	// Direct emergency construction has no source or carried kit.
	if k.courier == u.ID && k.emergency {
		return
	}
	if k.courier == u.ID && k.loaded {
		v.Action = "kit-deliver"
		return
	}
	s := g.alive(k.source)
	if !weltsReadySource(s, p.ID, "hq") && !(b.kind == "hq" && weltsReadySource(s, p.ID, "yard")) {
		s, _ = g.weltsSource(p, b.kind, pos(u), k.tried)
	}
	if s != nil {
		v.Action, v.DX, v.DY = "kit-pickup", wirePos(s.X), wirePos(s.Y)
	}
}
