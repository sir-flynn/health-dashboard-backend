package heart

import "health-dashboard/internal/model"

const (
	// lag is how long the heart rate can keep climbing after a set.
	lag = 30
	// longRest is as far after a set as its recovery is followed.
	longRest = 180
	// dropAfter is when the drop is read, in seconds after the set. A fixed time makes sets comparable.
	dropAfter = 60
	// dropNear is how close to that moment a reading has to be.
	dropNear = 10
	// peakSilence and restSilence are the longest gaps in the readings before a figure is left out.
	// Readings come about every 5 seconds, and the watch often loses the pulse during a lift.
	peakSilence = 15
	restSilence = 30
)

// setHeart reads one set. A figure that cannot be trusted is left out, and Doubt says why.
func setHeart(s model.Session, ex model.SessionExercise, i int, beats []model.Beat) model.SetHeart {
	set, sure := paced(ex, ex.ActualSets[i])
	if !sure {
		return model.SetHeart{Doubt: model.DoubtTimes}
	}
	out := model.SetHeart{Start: set.From, End: set.To}
	until := restEnds(s, set.To)
	if i+1 < len(ex.ActualSets) && unix(ex.ActualSets[i+1].At) == 0 {
		until = set.To // The next set has no time, so the rest may have ended at once.
	}
	settled := set.To + lag
	if until < settled {
		out.Doubt = model.DoubtRest
		return out
	}
	if silence(beats, set.To, settled) > peakSilence {
		out.Doubt = model.DoubtReadings
		return out
	}
	// The first half of a set still shows the heart rate from before it.
	out.Peak, _, _ = stats(beats, (set.From+set.To)/2, settled)
	moment := set.To + dropAfter
	if until < moment {
		return out
	}
	if silence(beats, settled, until) > restSilence {
		out.Doubt = model.DoubtReadings
	} else {
		_, out.Low, _ = stats(beats, settled, until)
	}
	if _, _, after := stats(beats, moment-dropNear, min(moment+dropNear, until)); after > 0 {
		drop := out.Peak - after
		out.Drop = &drop
	} else {
		out.Doubt = model.DoubtReadings
	}
	return out
}

// silence is the longest time without a reading.
func silence(beats []model.Beat, from, to int64) int64 {
	last, longest := from, int64(0)
	for _, beat := range beats {
		if beat[0] >= from && beat[0] <= to {
			longest = max(longest, beat[0]-last)
			last = beat[0]
		}
	}
	return max(longest, to-last)
}

func stats(beats []model.Beat, from, to int64) (peak, low, average int) {
	var total, count int64
	for _, beat := range beats {
		if beat[0] < from || beat[0] > to {
			continue
		}
		bpm := int(beat[1])
		peak = max(peak, bpm)
		if low == 0 || bpm < low {
			low = bpm
		}
		total += beat[1]
		count++
	}
	if count > 0 {
		average = int((total + count/2) / count)
	}
	return peak, low, average
}
