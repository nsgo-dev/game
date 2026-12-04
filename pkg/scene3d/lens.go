package scene3d

import "math"

// SensorFit selects which sensor dimension a focal-length lens uses.
type SensorFit string

const (
	SensorFitAuto       SensorFit = "auto"
	SensorFitHorizontal SensorFit = "horizontal"
	SensorFitVertical   SensorFit = "vertical"
)

// FOVYFromFocalLength converts a focal length and sensor to a vertical field
// of view in radians. Auto uses the sensor width for landscape frames and the
// sensor height for portrait frames, matching Blender's sensor-fit rule.
func FOVYFromFocalLength(focalLength, sensorWidth, sensorHeight, aspect float32, fit SensorFit) float32 {
	if focalLength <= 0 || sensorWidth <= 0 || sensorHeight <= 0 || aspect <= 0 {
		return 0
	}
	if fit == SensorFitAuto || fit == "" {
		if aspect >= 1 {
			fit = SensorFitHorizontal
		} else {
			// Blender keeps the sensor width as the fitted dimension when
			// the frame is portrait, so it becomes the vertical sensor size.
			return 2 * float32(math.Atan(float64(sensorWidth/(2*focalLength))))
		}
	}
	if fit == SensorFitVertical {
		return 2 * float32(math.Atan(float64(sensorHeight/(2*focalLength))))
	}
	halfX := sensorWidth / (2 * focalLength)
	return 2 * float32(math.Atan(float64(halfX/aspect)))
}
