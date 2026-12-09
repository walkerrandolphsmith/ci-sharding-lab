class RateLimiter
  def initialize(limit:, window_seconds:, clock: -> { Process.clock_gettime(Process::CLOCK_MONOTONIC) })
    @limit = limit
    @window = window_seconds
    @clock = clock
    @hits = Hash.new { |h, k| h[k] = [] }
  end

  def allow?(key)
    now = @clock.call
    @hits[key].reject! { |t| t <= now - @window }
    return false if @hits[key].size >= @limit

    @hits[key] << now
    true
  end
end
