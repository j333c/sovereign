package optical

import (
	"context"
	"strings"
	"testing"
)

func TestContainerOpticalDriver_ProbeAndBYOLib(t *testing.T) {
	driver := NewContainerOpticalDriver("/dev/sr0", "/data", func(_ context.Context, cmd []string) (string, string, error) {
		if len(cmd) >= 2 && cmd[0] == "sh" {
			return "READY\nBYO_CSS\n9175040\n", "", nil // ~4.37 GiB DVD-5
		}
		if len(cmd) > 0 && cmd[0] == "blkid" {
			return "DEVNAME=/dev/sr0\nLABEL=FAMILY_DVD\nUUID=123456\nTYPE=udf\n", "", nil
		}
		return "", "", nil
	}, nil, nil)

	st, err := driver.GetDriveStatus(context.Background())
	if err != nil {
		t.Fatalf("GetDriveStatus: %v", err)
	}
	if !st.DriveReady {
		t.Fatalf("expected DriveReady=true")
	}
	if !driver.HasBYOLib() {
		t.Fatalf("expected HasBYOLib=true")
	}
	if st.Disc.DiscType != DiscTypeDVD {
		t.Fatalf("expected plain UDF DVD-5 to classify as dvd, got %q", st.Disc.DiscType)
	}
	if st.Disc.SizeBytes != 9175040*512 {
		t.Fatalf("unexpected SizeBytes: %d", st.Disc.SizeBytes)
	}
}

func TestContainerOpticalDriver_DVDRipInvokesDVDBackupAndFFmpeg(t *testing.T) {
	var capturedScript string
	var capturedArgs []string
	driver := NewContainerOpticalDriver("/dev/sr0", "/data", func(_ context.Context, cmd []string) (string, string, error) {
		if len(cmd) >= 7 && cmd[0] == "sh" {
			capturedScript = cmd[2]
			capturedArgs = cmd[3:]
		}
		return "", "", nil
	}, nil, nil)

	disc := DiscInfo{Inserted: true, DiscType: DiscTypeDVD, Label: "My Movie; rm -rf /"}
	if err := driver.RipDisc(context.Background(), disc, "/data/media/staging/discs/test", nil); err != nil {
		t.Fatalf("RipDisc: %v", err)
	}
	if !strings.Contains(capturedScript, "dvdbackup") || !strings.Contains(capturedScript, "ffmpeg") {
		t.Fatalf("expected rip script to invoke dvdbackup and ffmpeg")
	}
	if len(capturedArgs) != 5 || capturedArgs[0] != "sh" || !strings.HasPrefix(capturedArgs[4], "/data/media/movies/") {
		t.Fatalf("unexpected args: %v", capturedArgs)
	}
	if strings.Contains(capturedArgs[4], ";") || strings.Contains(capturedArgs[4], " ") {
		t.Fatalf("output filename must be sanitized: %q", capturedArgs[4])
	}
}

func TestContainerOpticalDriver_EmptyTrayDoesNotClaimAudioCD(t *testing.T) {
	driver := NewContainerOpticalDriver("/dev/sr0", "/data", func(_ context.Context, cmd []string) (string, string, error) {
		if len(cmd) >= 2 && cmd[0] == "sh" {
			// Placeholder sysfs size returned by USB optical drives when empty.
			return "READY\n2097151\n", "", nil
		}
		if len(cmd) > 0 && cmd[0] == "blkid" {
			return "", "", context.DeadlineExceeded
		}
		if len(cmd) > 0 && cmd[0] == "blockdev" {
			return "", "No medium found", context.DeadlineExceeded
		}
		return "", "", nil
	}, nil, nil)

	st, err := driver.GetDriveStatus(context.Background())
	if err != nil {
		t.Fatalf("GetDriveStatus: %v", err)
	}
	if !st.DriveReady {
		t.Fatalf("expected DriveReady=true")
	}
	if st.Disc.Inserted || st.Disc.DiscType != DiscTypeNone {
		t.Fatalf("expected empty tray (no Audio CD false positive), got %+v", st.Disc)
	}
}
