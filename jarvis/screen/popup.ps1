Add-Type -AssemblyName PresentationFramework, PresentationCore, WindowsBase
$xaml = @'
<Window xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation' xmlns:x='http://schemas.microsoft.com/winfx/2006/xaml'
        Title='Jarvis' WindowStyle='None' AllowsTransparency='True' Background='Transparent' Topmost='True' ShowInTaskbar='False'
        ShowActivated='False' ResizeMode='NoResize' SizeToContent='WidthAndHeight' FontFamily='Segoe UI' FontSize='13'>
  <Window.Resources>
    <Style TargetType='Button'>
      <Setter Property='Foreground' Value='White'/>
      <Setter Property='Background' Value='Transparent'/>
      <Setter Property='Focusable' Value='False'/>
      <Setter Property='Cursor' Value='Hand'/>
      <Setter Property='Template'>
        <Setter.Value>
          <ControlTemplate TargetType='Button'>
            <Border x:Name='face' Background='{TemplateBinding Background}' CornerRadius='8' Padding='{TemplateBinding Padding}'>
              <ContentPresenter VerticalAlignment='Center' HorizontalAlignment='{TemplateBinding HorizontalContentAlignment}'/>
            </Border>
            <ControlTemplate.Triggers>
              <Trigger Property='IsMouseOver' Value='True'><Setter TargetName='face' Property='Background' Value='#3F3F4A'/></Trigger>
            </ControlTemplate.Triggers>
          </ControlTemplate>
        </Setter.Value>
      </Setter>
    </Style>
  </Window.Resources>
  <Border Background='#F51C1C22' BorderBrush='#24FFFFFF' BorderThickness='1' CornerRadius='16' Padding='8' TextOptions.TextFormattingMode='Display'>
    <StackPanel>
      <StackPanel x:Name='panel' Visibility='Collapsed' Width='336'>
        <TextBlock Text='Running now' Foreground='#A1A1AA' FontSize='12' FontWeight='SemiBold' Margin='8,6,8,8'/>
        <StackPanel x:Name='list'/>
        <Border Height='1' Background='#1FFFFFFF' Margin='0,4,0,8'/>
      </StackPanel>
      <DockPanel LastChildFill='False'>
        <Button x:Name='talk' DockPanel.Dock='Left' FontFamily='Segoe MDL2 Assets' FontSize='16' Content='&#xE720;' Foreground='#93C5FD' Background='#262F4D' Width='40' Height='32' HorizontalContentAlignment='Center' ToolTip='Say "Jarvis", or click to talk (Ctrl+Alt+T)' Visibility='Collapsed'/>
        <StackPanel x:Name='face' DockPanel.Dock='Left' Orientation='Horizontal' Height='32' Margin='8,0,8,0' Background='Transparent'>
          <TextBlock x:Name='icon' FontFamily='Segoe MDL2 Assets' FontSize='18' VerticalAlignment='Center'/>
          <StackPanel x:Name='bars' Orientation='Horizontal' Height='24' Margin='10,0,0,0'/>
          <TextBlock x:Name='caption' Foreground='#FDE68A' FontSize='12' VerticalAlignment='Center' Margin='10,0,0,0' Visibility='Collapsed'/>
        </StackPanel>
        <Button x:Name='stop' DockPanel.Dock='Right' FontFamily='Segoe MDL2 Assets' FontSize='11' Content='&#xE711;' Foreground='#D4D4D8' Width='32' Height='32' Margin='4,0,0,0' HorizontalContentAlignment='Center' ToolTip='Stop Jarvis (Ctrl+Alt+J)'/>
        <Button x:Name='count' DockPanel.Dock='Right' Background='#262F4D' Padding='12,0,10,0' Height='32' Margin='4,0,0,0' Visibility='Collapsed' ToolTip='Show running work'>
          <StackPanel Orientation='Horizontal'>
            <Ellipse x:Name='pulse' Width='8' Height='8' Fill='#60A5FA' VerticalAlignment='Center'/>
            <TextBlock x:Name='total' Foreground='#DBEAFE' FontWeight='SemiBold' Margin='8,0,8,1' VerticalAlignment='Center'/>
            <TextBlock x:Name='arrow' FontFamily='Segoe MDL2 Assets' FontSize='9' Foreground='#93C5FD' VerticalAlignment='Center' Text='&#xE70E;'/>
          </StackPanel>
        </Button>
        <Button x:Name='standby' DockPanel.Dock='Right' Background='#2F2F38' Width='32' Height='32' Margin='4,0,0,0' HorizontalContentAlignment='Center' ToolTip='Stand by until you say Jarvis or click Talk (Ctrl+Alt+S)' Visibility='Collapsed'>
          <Rectangle Width='11' Height='11' RadiusX='2.5' RadiusY='2.5' Fill='#E9D5FF'/>
        </Button>
        <Button x:Name='interrupt' DockPanel.Dock='Right' FontFamily='Segoe MDL2 Assets' FontSize='16' Content='&#xE720;' Foreground='#D8B4FE' Background='#3A2F4F' Width='40' Height='32' Margin='4,0,0,0' HorizontalContentAlignment='Center' ToolTip='Stop speaking and listen to me (Ctrl+Alt+I)' Visibility='Collapsed'/>
      </DockPanel>
    </StackPanel>
  </Border>
</Window>
'@
$window = [System.Windows.Markup.XamlReader]::Parse($xaml)
$face, $icon, $bars, $caption, $panel, $list, $count, $pulse, $total, $arrow, $stop, $standby, $talk, $interrupt = 'face', 'icon', 'bars', 'caption', 'panel', 'list', 'count', 'pulse', 'total', 'arrow', 'stop', 'standby', 'talk', 'interrupt' | ForEach-Object { $window.FindName($_) }
$naming = [System.Windows.Automation.AutomationProperties]
$naming::SetName($stop, 'Stop Jarvis')
$naming::SetName($count, 'Running work')
$naming::SetName($standby, 'Stand by')
$naming::SetName($talk, 'Talk')
$naming::SetName($interrupt, 'Interrupt')

function Send($line) { [Console]::Out.WriteLine($line); [Console]::Out.Flush() }
function Brush($color) { [System.Windows.Media.BrushConverter]::new().ConvertFromString($color) }

$looks = @{
  Starting = @{ Glyph = 0xE720; Color = '#A1A1AA'; Motion = 'dots' }
  Paused   = @{ Glyph = 0xEC54; Color = '#A1A1AA'; Motion = 'none' }
  Waiting  = @{ Glyph = 0xE720; Color = '#93C5FD'; Motion = 'none' }
  Hearing  = @{ Glyph = 0xE720; Color = '#4ADE80'; Motion = 'level' }
  NameNeeded = @{ Glyph = 0xE720; Color = '#FDE68A'; Motion = 'none' }
  Thinking = @{ Glyph = 0xE720; Color = '#FBBF24'; Motion = 'dots' }
  Speaking = @{ Glyph = 0xE767; Color = '#D8B4FE'; Motion = 'wave' }
}
$barCount = 7
$shape = 0.45, 0.7, 0.9, 1.0, 0.9, 0.7, 0.45
1..$barCount | ForEach-Object {
  [void]$bars.Children.Add((New-Object System.Windows.Shapes.Rectangle -Property @{
    Width = 4; Height = 4; RadiusX = 2; RadiusY = 2; Margin = '1.5,0,1.5,0'; VerticalAlignment = 'Center' }))
}
$script:motion = 'none'; $script:level = 0.0; $script:shown = 0.0; $script:beat = 0; $script:ticks = 0

function Show-State($name, $text) {
  $look = $looks[$name]
  $icon.Text = [string][char]$look.Glyph
  $icon.Foreground = Brush $look.Color
  foreach ($bar in $bars.Children) { $bar.Fill = $icon.Foreground; $bar.Height = 4; $bar.Opacity = 1 }
  $bars.Visibility = $(if ($look.Motion -eq 'none') { 'Collapsed' } else { 'Visible' })
  $face.ToolTip = $text
  $caption.Text = $text
  $caption.Visibility = $(if ($name -eq 'NameNeeded') { 'Visible' } else { 'Collapsed' })
  $standby.Visibility = $(if ($name -in 'Hearing', 'NameNeeded', 'Thinking', 'Speaking') { 'Visible' } else { 'Collapsed' })
  $talk.Visibility = $(if ($name -eq 'Waiting') { 'Visible' } else { 'Collapsed' })
  $face.Visibility = $(if ($name -eq 'Waiting') { 'Collapsed' } else { 'Visible' })
  $interrupt.Visibility = $(if ($name -eq 'Speaking') { 'Visible' } else { 'Collapsed' })
  $naming::SetName($icon, $text)
  $script:motion = $look.Motion; $script:level = 0.0; $script:shown = 0.0
}

function Move-Bars {
  if ($script:motion -eq 'none') { return }
  $script:beat++
  $script:shown += ($script:level - $script:shown) * 0.45
  for ($i = 0; $i -lt $barCount; $i++) {
    $bar = $bars.Children[$i]
    switch ($script:motion) {
      'level' { $bar.Height = 4 + 20 * $script:shown * $shape[$i] }
      'wave'  { $bar.Height = 5 + 18 * $shape[$i] * [Math]::Abs([Math]::Sin($script:beat * 0.16 + $i * 1.3)) }
      'dots'  { $bar.Opacity = 0.25 + 0.75 * [Math]::Pow([Math]::Max(0, [Math]::Sin($script:beat * 0.18 - $i * 0.7)), 2) }
    }
  }
}

$cardLooks = @{
  work    = @{ Glyph = 0xE756; Color = '#C4B5FD'; Tile = '#332B4D' }
  review  = @{ Glyph = 0xE721; Color = '#93C5FD'; Tile = '#22324F' }
  post    = @{ Glyph = 0xE8BD; Color = '#6EE7B7'; Tile = '#1D3D34' }
  approve = @{ Glyph = 0xE73E; Color = '#FCD34D'; Tile = '#42361B' }
}
$cardXaml = @'
<Border xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation' xmlns:x='http://schemas.microsoft.com/winfx/2006/xaml'
        Background='#2A2A32' CornerRadius='12' Padding='10' Margin='0,0,0,6'>
  <DockPanel>
    <Border x:Name='tile' DockPanel.Dock='Left' Width='36' Height='36' CornerRadius='10' VerticalAlignment='Center'>
      <TextBlock x:Name='glyph' FontFamily='Segoe MDL2 Assets' FontSize='16' HorizontalAlignment='Center' VerticalAlignment='Center'/>
    </Border>
    <ContentControl x:Name='action' DockPanel.Dock='Right' Focusable='False' VerticalAlignment='Center' Margin='10,0,0,0'/>
    <StackPanel VerticalAlignment='Center' Margin='10,0,0,0'>
      <TextBlock x:Name='title' Foreground='White' FontWeight='SemiBold' TextWrapping='Wrap' TextTrimming='CharacterEllipsis' LineHeight='17' LineStackingStrategy='BlockLineHeight' MaxHeight='34'/>
      <TextBlock x:Name='elapsed' Foreground='#A1A1AA' FontSize='12' Margin='0,2,0,0'/>
    </StackPanel>
  </DockPanel>
</Border>
'@
$script:clocks = @()

function Update-Clocks {
  $now = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
  foreach ($clock in $script:clocks) {
    $seconds = [int][Math]::Max(0, $now - $clock.Since)
    $clock.Text.Text = 'Running for {0}:{1:00}' -f [Math]::Floor($seconds / 60), ($seconds % 60)
  }
}

function Show-List($visible) {
  $panel.Visibility = $(if ($visible) { 'Visible' } else { 'Collapsed' })
  $arrow.Text = [string][char]$(if ($visible) { 0xE70D } else { 0xE70E })
}

function Show-Jobs($jobs) {
  $list.Children.Clear()
  $script:clocks = @()
  foreach ($job in $jobs) {
    $kind, $since, $canOpen, $name = $job -split "`t"
    $look = $(if ($cardLooks[$kind]) { $cardLooks[$kind] } else { $cardLooks.work })
    $card = [System.Windows.Markup.XamlReader]::Parse($cardXaml)
    $card.FindName('tile').Background = Brush $look.Tile
    $card.FindName('glyph').Text = [string][char]$look.Glyph
    $card.FindName('glyph').Foreground = Brush $look.Color
    $card.FindName('title').Text = $name
    $card.FindName('title').ToolTip = $name
    $script:clocks += @{ Text = $card.FindName('elapsed'); Since = [long]$since }
    if ($canOpen) {
      $button = New-Object System.Windows.Controls.Button -Property @{ Tag = $name; Content = 'Open'; Height = 32; Padding = '14,0,14,1'; Background = (Brush '#3B4A78'); ToolTip = 'Open in a new tab' }
      $button.Style = $window.FindResource([System.Windows.Controls.Button])
      $button.Add_Click({ param($sender) Send "open|$($sender.Tag)"; Show-List $false })
      $naming::SetName($button, "Open: $name")
      $card.FindName('action').Content = $button
    }
    [void]$list.Children.Add($card)
  }
  Update-Clocks
  $total.Text = "$($jobs.Count) running"
  $count.Visibility = $(if ($jobs.Count) { 'Visible' } else { 'Collapsed' })
  if (-not $jobs.Count) { Show-List $false }
}

$kill = { $window.Hide(); Send 'kill' }
$stop.Add_Click($kill)
$count.Add_Click({ Show-List (-not $panel.IsVisible) })
$standby.Add_Click({ Send 'standby' })
$talk.Add_Click({ Send 'talk' })
$interrupt.Add_Click({ Send 'interrupt' })
$window.Add_MouseLeftButtonDown({ $window.DragMove() })
$window.Add_SizeChanged({
  $area = [System.Windows.SystemParameters]::WorkArea
  $window.Left = $area.Right - $window.ActualWidth - 16
  $window.Top = $area.Bottom - $window.ActualHeight - 16
})

Add-Type -Namespace Jarvis -Name Hotkey -MemberDefinition '[DllImport("user32.dll")] public static extern bool RegisterHotKey(IntPtr window, int id, uint modifiers, uint key);'
$ctrlAltNoRepeat = 0x4003; $keyJ = 0x4A; $keyI = 0x49; $keyS = 0x53; $keyT = 0x54; $killId = 1; $interruptId = 2; $standbyId = 3; $talkId = 4; $hotkeyMessage = 0x0312
[void][Jarvis.Hotkey]::RegisterHotKey([IntPtr]::Zero, $killId, $ctrlAltNoRepeat, $keyJ)
[void][Jarvis.Hotkey]::RegisterHotKey([IntPtr]::Zero, $interruptId, $ctrlAltNoRepeat, $keyI)
[void][Jarvis.Hotkey]::RegisterHotKey([IntPtr]::Zero, $standbyId, $ctrlAltNoRepeat, $keyS)
[void][Jarvis.Hotkey]::RegisterHotKey([IntPtr]::Zero, $talkId, $ctrlAltNoRepeat, $keyT)
[System.Windows.Interop.ComponentDispatcher]::add_ThreadPreprocessMessage({
  param($message, $handled)
  $details = $(if ($message.Value) { $message.Value } else { $message })
  if ($details.message -ne $hotkeyMessage) { return }
  switch ([int]$details.wParam) { $interruptId { Send 'interrupt' } $standbyId { Send 'standby' } $talkId { Send 'talk' } $killId { & $kill } }
})

$chime = New-Object System.Media.SoundPlayer 'C:\Windows\Media\Speech On.wav'
$reader = New-Object System.IO.StreamReader ([Console]::OpenStandardInput())
$script:pending = $reader.ReadLineAsync()
$timer = New-Object System.Windows.Threading.DispatcherTimer -Property @{ Interval = [TimeSpan]::FromMilliseconds(40) }
$timer.Add_Tick({
  while ($script:pending.IsCompleted) {
    $line = $script:pending.Result
    if ($null -eq $line) { $timer.Stop(); $window.Close(); return }
    $kind, $values = $line -split '\|'
    switch ($kind) {
      'chime' { $chime.Play() }
      'state' { Show-State $values[0] $values[1] }
      'level' { $script:level = [double]::Parse($values, [Globalization.CultureInfo]::InvariantCulture) }
      'jobs'  { Show-Jobs @($values | Where-Object { $_ }) }
    }
    $script:pending = $reader.ReadLineAsync()
  }
  Move-Bars
  $script:ticks++
  if ($script:clocks.Count) { $pulse.Opacity = 0.55 + 0.45 * [Math]::Sin($script:ticks * 0.1) }
  if ($script:ticks % 25 -eq 0) { Update-Clocks }
})
Show-State 'Starting' 'Starting'
$timer.Start()
[void]$window.ShowDialog()
